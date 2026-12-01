package query

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorcon/rcon"
	"github.com/ips-hosting/game-images/cartridge"
	"github.com/wisp-gg/gamequery"
	"github.com/wisp-gg/gamequery/api"
)

// Timeout bounds one query (one request and its response).
const Timeout = 5 * time.Second

// maxResponseSize limits HTTP query responses.
const maxResponseSize = 1 << 20

// ErrNoQuery is returned for definitions without a query.
var ErrNoQuery = errors.New("the definition has no query")

func noRedirects(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

var (
	httpClient         = &http.Client{Timeout: Timeout, CheckRedirect: noRedirects}
	insecureHTTPClient = &http.Client{
		Timeout:       Timeout,
		CheckRedirect: noRedirects,
		// Game servers serve self-signed certificates; the definition opts in with insecure: true.
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, // #nosec G402
	}
)

// Run queries the server at host (an IP address) with the rendered query of a start plan. The ports are the exposed
// ports of the plan.
func Run(ctx context.Context, host string, q *cartridge.PlanQuery) (result Result, err error) {
	// The protocol libraries parse what the game server sends; a malformed answer must never take down ipsd.
	defer func() {
		if recovered := recover(); recovered != nil {
			result, err = Result{}, fmt.Errorf("invalid %s response: %v", q.Protocol, recovered)
		}
	}()
	switch q.Protocol {
	case cartridge.QueryNone, "":
		return result, ErrNoQuery
	case cartridge.QueryA2S:
		result, err = queryA2S(host, q)
	case cartridge.QueryMinecraft:
		result, err = queryMinecraft(host, q)
	case cartridge.QueryRcon:
		result, err = queryRcon(host, q)
	case cartridge.QueryHTTP:
		result, err = queryHTTP(ctx, host, q)
	default:
		return result, fmt.Errorf("unsupported query protocol %q", q.Protocol)
	}
	if err != nil {
		return Result{}, err
	}
	result.Clamp()
	return result, nil
}

func exposedPort(port *cartridge.PortInfo, name string) (uint16, error) {
	if port == nil || port.Exposed <= 0 || port.Exposed > 65535 {
		return 0, fmt.Errorf("the %s port is not allocated", name)
	}
	return uint16(port.Exposed), nil
}

func gameQuery(game string, host string, port uint16) (api.Response, error) {
	timeout := Timeout
	return gamequery.Query(api.Request{Game: game, IP: host, Port: port, Timeout: &timeout})
}

func queryA2S(host string, q *cartridge.PlanQuery) (Result, error) {
	port, err := exposedPort(q.Port, "query")
	if err != nil {
		return Result{}, err
	}
	res, err := gameQuery("source", host, port)
	if err != nil {
		return Result{}, err
	}
	result := Result{Name: res.Name, Players: res.Players.Current, MaxPlayers: res.Players.Max}
	if info, ok := res.Raw.(api.SourceQuery_A2SInfo); ok {
		result.Map, result.Version = info.Map, info.Version
	}
	for _, name := range res.Players.Names {
		if name != "" {
			result.PlayerList = append(result.PlayerList, Player{Name: name})
		}
	}
	return result, nil
}

func queryMinecraft(host string, q *cartridge.PlanQuery) (Result, error) {
	port, err := exposedPort(q.Port, "query")
	if err != nil {
		return Result{}, err
	}
	if q.FallbackPort != nil {
		// The UDP query (enable-query) first, then the server list ping on the fallback port.
		if res, err := gameQuery("minecraft_udp", host, port); err == nil {
			if raw, ok := res.Raw.(api.MinecraftUDPRaw); ok {
				result := Result{Name: raw.Hostname, Map: raw.Map, Version: raw.Version, Players: int(raw.NumPlayers), MaxPlayers: int(raw.MaxPlayers)}
				for _, name := range raw.Players {
					result.PlayerList = append(result.PlayerList, Player{Name: name})
				}
				return result, nil
			}
		}
		if port, err = exposedPort(q.FallbackPort, "fallback query"); err != nil {
			return Result{}, err
		}
	}
	res, err := gameQuery("minecraft_tcp", host, port)
	if err != nil {
		return Result{}, err
	}
	raw, ok := res.Raw.(api.MinecraftTCPRaw)
	if !ok {
		return Result{}, errors.New("invalid minecraft response")
	}
	result := Result{Name: raw.Description.Text, Version: raw.Version.Name, Players: raw.Players.Online, MaxPlayers: raw.Players.Max}
	for _, player := range raw.Players.Sample {
		result.PlayerList = append(result.PlayerList, Player{Name: player.Name, ID: player.ID})
	}
	return result, nil
}

func queryRcon(host string, q *cartridge.PlanQuery) (Result, error) {
	port, err := exposedPort(q.Port, "rcon")
	if err != nil {
		return Result{}, err
	}
	var result Result
	if q.CountLinesCommand != "" {
		output, err := executeRcon(host, port, q.Password, q.CountLinesCommand)
		if err != nil {
			return Result{}, err
		}
		result.Players = max(countLines(output)-q.CountLinesSkip, 0)
	}
	if q.Command != "" {
		output, err := executeRcon(host, port, q.Password, q.Command)
		if err != nil {
			return Result{}, err
		}
		if q.Pattern != "" {
			if err := applyPattern(&result, q.Pattern, output, q.CountLinesCommand == ""); err != nil {
				return Result{}, err
			}
		}
	}
	return result, nil
}

func countLines(output string) int {
	count := 0
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

// applyPattern fills the result from the named groups name, map, version, players and maxPlayers.
func applyPattern(result *Result, pattern string, output string, withPlayers bool) error {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("invalid query pattern: %w", err)
	}
	match := re.FindStringSubmatch(output)
	if match == nil {
		if len(output) > 300 {
			output = output[:300]
		}
		return fmt.Errorf("the query pattern does not match the response %q", output)
	}
	for i, name := range re.SubexpNames() {
		value := strings.TrimSpace(match[i])
		switch name {
		case "name":
			result.Name = value
		case "map":
			result.Map = value
		case "version":
			result.Version = value
		case "players":
			if withPlayers {
				n, err := strconv.Atoi(value)
				if err != nil {
					return fmt.Errorf("invalid player count %q", value)
				}
				result.Players = n
			}
		case "maxPlayers":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid max players %q", value)
			}
			result.MaxPlayers = n
		}
	}
	return nil
}

// ErrRconNotSent marks an RCON error that happened before the command was sent: no password, no connection, a failed
// login. Errors after that (the game closed the connection while it stops) may come after the command arrived.
var ErrRconNotSent = errors.New("rcon: command not sent")

// SendRcon sends one command over RCON, for the stop command of a definition (SPEC §12). It returns an error wrapping
// ErrRconNotSent when the command was certainly not sent.
func SendRcon(host string, port uint16, password string, command string) error {
	if password == "" {
		return fmt.Errorf("%w: the rcon password is not set", ErrRconNotSent)
	}
	conn, err := rcon.Dial(net.JoinHostPort(host, strconv.Itoa(int(port))), password, rcon.SetDialTimeout(Timeout), rcon.SetDeadline(Timeout))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRconNotSent, err)
	}
	defer conn.Close()
	_, err = conn.Execute(command)
	return err
}

func executeRcon(host string, port uint16, password string, command string) (string, error) {
	if password == "" {
		return "", errors.New("the rcon password is not set")
	}
	conn, err := rcon.Dial(net.JoinHostPort(host, strconv.Itoa(int(port))), password, rcon.SetDialTimeout(Timeout), rcon.SetDeadline(Timeout))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.Execute(command)
}

// URL returns the URL of an HTTP query: scheme://<host>:<exposed port><path>. The host is never configurable.
func URL(host string, q *cartridge.PlanQuery) (string, error) {
	scheme := q.Scheme
	if scheme == "" {
		scheme = "http"
	}
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("unsupported query scheme %q", scheme)
	}
	port, err := exposedPort(q.Port, "query")
	if err != nil {
		return "", err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "", fmt.Errorf("invalid server ip %q", host)
	}
	ref, err := url.Parse(q.Path)
	if err != nil || ref.Scheme != "" || ref.Host != "" || ref.User != nil || !strings.HasPrefix(ref.Path, "/") || strings.HasPrefix(q.Path, "//") {
		return "", fmt.Errorf("invalid query path %q", q.Path)
	}
	u := &url.URL{Scheme: scheme, Host: net.JoinHostPort(ip.String(), strconv.Itoa(int(port)))}
	u.Path, u.RawPath, u.RawQuery = ref.Path, ref.RawPath, ref.RawQuery
	return u.String(), nil
}

func queryHTTP(ctx context.Context, host string, q *cartridge.PlanQuery) (Result, error) {
	target, err := URL(host, q)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return Result{}, err
	}
	if q.User != "" || q.Password != "" {
		req.SetBasicAuth(q.User, q.Password)
	}
	client := httpClient
	if q.Insecure {
		client = insecureHTTPClient
	}
	res, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("the query endpoint answered %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize+1))
	if err != nil {
		return Result{}, err
	}
	if len(body) > maxResponseSize {
		return Result{}, errors.New("the query response is too large")
	}
	return ParseHTTP(body, q.Paths)
}
