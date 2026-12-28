package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- the remote API of Space Engineers signs with HMAC-SHA1
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"time"
)

var (
	httpClient     = &http.Client{CheckRedirect: noRedirects, Transport: transport(false)}
	insecureClient = &http.Client{CheckRedirect: noRedirects, Transport: transport(true)}
)

func noRedirects(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// transport never uses a proxy: the requests go to the container of the game.
func transport(insecure bool) *http.Transport {
	t := &http.Transport{MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second, ForceAttemptHTTP2: true}
	if insecure {
		// Game servers serve self-signed certificates; the integration opts in with insecure: true.
		t.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402
	}
	return t
}

func escapeURL(value string) (string, error) { return url.PathEscape(value), nil }

// do sends a request to a source. A source with a login gets a new token once when the game refuses the request.
func (e *Engine) do(ctx context.Context, id string, source Source, method string, path string, body []byte, values Values, retry bool) ([]byte, error) {
	port, err := containerPort(source, values.Ports)
	if err != nil {
		return nil, err
	}
	address, err := e.host.Address(ctx, port)
	if err != nil {
		return nil, err
	}
	insert := settingValues(values.Settings)
	if source.Login != nil {
		e.mu.Lock()
		token := e.tokens[id]
		e.mu.Unlock()
		if token == "" {
			if token, err = e.login(ctx, source, address, values); err != nil {
				return nil, err
			}
			e.mu.Lock()
			e.tokens[id] = token
			e.mu.Unlock()
		}
		insert["token"] = token
	}
	status, answer, err := send(ctx, source, address, method, path, body, insert, values.Settings)
	if err != nil {
		return nil, err
	}
	if source.Login != nil && (status == http.StatusUnauthorized || status == http.StatusForbidden) {
		e.mu.Lock()
		delete(e.tokens, id)
		e.mu.Unlock()
		if retry {
			return e.do(ctx, id, source, method, path, body, values, false)
		}
	}
	if status < 200 || status > 299 {
		message := clamp(errorMessage(answer))
		if status >= 400 && status < 500 && message != "" && status != http.StatusUnauthorized && status != http.StatusNotFound {
			return nil, &ActionError{Message: message}
		}
		return nil, fmt.Errorf("the game answered with status %d", status)
	}
	return answer, nil
}

// errorMessage finds the message in the error answer of a game.
func errorMessage(answer []byte) string {
	var document any
	if json.Unmarshal(answer, &document) != nil {
		return ""
	}
	for _, path := range []string{"errorMessage", "message", "error", "error.message", "Message"} {
		if text, ok := lookup(document, path).(string); ok {
			return text
		}
	}
	return ""
}

func (e *Engine) login(ctx context.Context, source Source, address string, values Values) (string, error) {
	insert := settingValues(values.Settings)
	document, err := expandJSON(source.Login.Body, insert, nil)
	if err != nil {
		return "", err
	}
	var body []byte
	if document != nil {
		if body, err = json.Marshal(document); err != nil {
			return "", err
		}
	}
	method := source.Login.Method
	if method == "" {
		method = http.MethodPost
	}
	plain := source
	plain.Headers = nil // they may need the token
	status, answer, err := send(ctx, plain, address, method, source.Login.Path, body, insert, values.Settings)
	if err != nil {
		return "", err
	}
	if status < 200 || status > 299 {
		return "", fmt.Errorf("the login was refused with status %d", status)
	}
	var response any
	if err := json.Unmarshal(answer, &response); err != nil {
		return "", err
	}
	token, _ := lookup(response, source.Login.Token).(string)
	if token == "" {
		return "", fmt.Errorf("the login returned no token")
	}
	return token, nil
}

func send(ctx context.Context, source Source, address string, method string, path string, body []byte, insert map[string]string, settings map[string]string) (int, []byte, error) {
	scheme := source.Scheme
	if scheme == "" {
		scheme = "http"
	}
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, scheme+"://"+address+source.BasePath+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	if req.URL.Host != address {
		return 0, nil, fmt.Errorf("invalid path %q", path)
	}
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, template := range source.Headers {
		value, err := expand(template, insert, escapeLine)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set(name, value)
	}
	if source.User != "" {
		req.SetBasicAuth(source.User, settings[source.PasswordSetting])
	}
	if source.Signing == "vrage" {
		if err := signVRage(req, settings[source.PasswordSetting], time.Now()); err != nil {
			return 0, nil, err
		}
	}
	client := httpClient
	if source.Insecure {
		client = insecureClient
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxReadSize+1))
	if err != nil {
		return 0, nil, err
	}
	if len(answer) > maxReadSize {
		return 0, nil, fmt.Errorf("the answer is too large")
	}
	return res.StatusCode, answer, nil
}

// signVRage signs a request for the remote API of Space Engineers: HMAC-SHA1 with the base64 key over the path, a nonce
// and the date.
func signVRage(req *http.Request, key string, now time.Time) error {
	secret, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(secret) == 0 {
		return fmt.Errorf("the security key is not valid")
	}
	random, err := rand.Int(rand.Reader, big.NewInt(1<<31-1))
	if err != nil {
		return err
	}
	nonce := random.String()
	date := now.UTC().Format(http.TimeFormat)
	mac := hmac.New(sha1.New, secret)
	fmt.Fprintf(mac, "%s\r\n%s\r\n%s\r\n", req.URL.RequestURI(), nonce, date)
	req.Header.Set("Date", date)
	req.Header.Set("Authorization", nonce+":"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return nil
}
