// Package mods resolves and installs the mods of a definition (SPEC §7.4). Engines resolve
// the files differently (the platform through its API, the standalone images with the user's
// own CurseForge API key) and share the installation: verified downloads into a stash inside
// the data directory, symlinks in the mods directory, removal of mods that are no longer listed.
package mods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/fetch"
)

// File is one mod file to install.
type File struct {
	ModID       int    `json:"modId"`
	FileID      int    `json:"fileId"`
	ModName     string `json:"modName"`
	DisplayName string `json:"displayName"`
	FileName    string `json:"fileName"`
	DownloadURL string `json:"downloadUrl"`
	SHA1        string `json:"sha1"`
	Size        int64  `json:"size"`
	// Dependency is true for files that were added as a required dependency of a listed mod.
	Dependency bool `json:"dependency,omitempty"`
}

// MaxResolved limits the files of one resolution, dependencies included.
const MaxResolved = 512

// CurseForge release types and relation types of the CurseForge API.
const (
	releaseTypeRelease     = 1
	releaseTypeBeta        = 2
	relationRequired       = 3
	hashAlgorithmSHA1      = 1
	defaultCurseForgeAPI   = "https://api.curseforge.com"
	curseForgeTimeout      = 30 * time.Second
	curseForgeMaxBodyBytes = 8 << 20
)

var curseForgeTransport = fetch.PublicTransport()

// defaultCurseForgeClient connects only to public addresses and follows no redirects: Go would forward the x-api-key
// header to the redirect target.
func defaultCurseForgeClient() *http.Client {
	return &http.Client{
		Timeout:       curseForgeTimeout,
		Transport:     curseForgeTransport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// CurseForge resolves mods with the CurseForge API (https://docs.curseforge.com/rest-api/).
type CurseForge struct {
	APIKey  string
	Client  *http.Client // nil: a client with a 30 s timeout, public addresses only and no redirects
	BaseURL string       // empty: https://api.curseforge.com
}

// CurseForgeFile is a file object of the CurseForge API (the fields used here).
type CurseForgeFile struct {
	ID          int    `json:"id"`
	GameID      int    `json:"gameId"`
	ModID       int    `json:"modId"`
	IsAvailable bool   `json:"isAvailable"`
	DisplayName string `json:"displayName"`
	FileName    string `json:"fileName"`
	ReleaseType int    `json:"releaseType"`
	FileLength  int64  `json:"fileLength"`
	DownloadURL string `json:"downloadUrl"`
	Hashes      []struct {
		Value string `json:"value"`
		Algo  int    `json:"algo"`
	} `json:"hashes"`
	Dependencies []struct {
		ModID        int `json:"modId"`
		RelationType int `json:"relationType"`
	} `json:"dependencies"`
}

type curseForgeMod struct {
	ID          int              `json:"id"`
	GameID      int              `json:"gameId"`
	Name        string           `json:"name"`
	LatestFiles []CurseForgeFile `json:"latestFiles"`
}

// SelectFile picks the file to install from the latest files of a mod: the newest available
// release, else the newest beta, else the newest file. It returns nil for an empty list.
func SelectFile(files []CurseForgeFile) *CurseForgeFile {
	var best *CurseForgeFile
	rank := func(f *CurseForgeFile) int {
		switch {
		case !f.IsAvailable:
			return 0
		case f.ReleaseType == releaseTypeRelease:
			return 3
		case f.ReleaseType == releaseTypeBeta:
			return 2
		default:
			return 1
		}
	}
	for i := range files {
		f := &files[i]
		if best == nil || rank(f) > rank(best) || (rank(f) == rank(best) && f.ID > best.ID) {
			best = f
		}
	}
	return best
}

// ModError is a mod that could not be resolved. The other mods are resolved anyway; engines
// keep the installed files of a failed mod (Install, retain).
type ModError struct {
	ModID int
	Err   error
}

func (e ModError) Error() string { return e.Err.Error() }
func (e ModError) Unwrap() error { return e.Err }

// errNotFound is a 404 of the CurseForge API.
var errNotFound = errors.New("not found on CurseForge")

// Resolve resolves the references of a mods plan to files: pinned files as given, the others
// with SelectFile, plus the required dependencies of every file (newest file, recursively).
// A mod listed in the plan wins over the same mod as a dependency. A mod that cannot be used
// (not found, another game, no files, no third-party downloads, no checksum) is reported in
// failed and skipped; errors of the API itself (key rejected, unreachable) abort.
func (c *CurseForge) Resolve(ctx context.Context, plan cartridge.PlanMods) (files []File, failed []ModError, err error) {
	if c.APIKey == "" {
		return nil, nil, errors.New("a CurseForge API key is required to install mods")
	}
	type item struct {
		ref        cartridge.ModRef
		dependency bool
	}
	queue := make([]item, 0, len(plan.Mods))
	queued := map[int]bool{}
	for _, ref := range plan.Mods {
		queue = append(queue, item{ref: ref})
		queued[ref.ModID] = true
	}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if len(files) >= MaxResolved {
			return nil, nil, fmt.Errorf("more than %d mod files including dependencies", MaxResolved)
		}
		file, resolved, err := c.resolveOne(ctx, plan.GameID, next.ref)
		if err != nil {
			if !errors.As(err, new(ModError)) {
				return nil, nil, err
			}
			failed = append(failed, err.(ModError))
			continue
		}
		resolved.Dependency = next.dependency
		files = append(files, resolved)
		for _, dependency := range file.Dependencies {
			if dependency.RelationType == relationRequired && dependency.ModID > 0 && !queued[dependency.ModID] {
				queued[dependency.ModID] = true
				queue = append(queue, item{ref: cartridge.ModRef{ModID: dependency.ModID}, dependency: true})
			}
		}
	}
	return files, failed, nil
}

// resolveOne resolves one reference; problems of the mod itself are a ModError.
func (c *CurseForge) resolveOne(ctx context.Context, gameID int, ref cartridge.ModRef) (*CurseForgeFile, File, error) {
	modError := func(err error) (*CurseForgeFile, File, error) {
		return nil, File{}, ModError{ModID: ref.ModID, Err: err}
	}
	mod, err := c.mod(ctx, ref.ModID)
	if errors.Is(err, errNotFound) {
		return modError(err)
	} else if err != nil {
		return nil, File{}, err
	}
	if gameID != 0 && mod.GameID != gameID {
		return modError(fmt.Errorf("mod %d (%s) belongs to another game", mod.ID, mod.Name))
	}
	var file *CurseForgeFile
	if ref.FileID != 0 {
		if file, err = c.file(ctx, ref.ModID, ref.FileID); errors.Is(err, errNotFound) {
			return modError(err)
		} else if err != nil {
			return nil, File{}, err
		}
	} else if file = SelectFile(mod.LatestFiles); file == nil {
		return modError(fmt.Errorf("mod %d (%s) has no files", mod.ID, mod.Name))
	}
	resolved, err := toFile(mod, file)
	if err != nil {
		return modError(err)
	}
	return file, resolved, nil
}

func toFile(mod *curseForgeMod, file *CurseForgeFile) (File, error) {
	out := File{
		ModID: mod.ID, FileID: file.ID, ModName: mod.Name, DisplayName: file.DisplayName,
		FileName: file.FileName, DownloadURL: file.DownloadURL, Size: file.FileLength,
	}
	if file.ModID != 0 && file.ModID != mod.ID {
		return out, fmt.Errorf("file %d does not belong to mod %d (%s)", file.ID, mod.ID, mod.Name)
	}
	if out.DownloadURL == "" {
		return out, fmt.Errorf("mod %d (%s) does not allow downloads by third-party tools; download %s from CurseForge and upload it yourself", mod.ID, mod.Name, file.FileName)
	}
	for _, hash := range file.Hashes {
		if hash.Algo == hashAlgorithmSHA1 {
			out.SHA1 = hash.Value
		}
	}
	if out.SHA1 == "" {
		return out, fmt.Errorf("mod %d (%s): file %s has no SHA-1 checksum", mod.ID, mod.Name, file.FileName)
	}
	return out, nil
}

func (c *CurseForge) mod(ctx context.Context, modID int) (*curseForgeMod, error) {
	var out curseForgeMod
	if err := c.get(ctx, "/v1/mods/"+strconv.Itoa(modID), &out); err != nil {
		return nil, fmt.Errorf("mod %d: %w", modID, err)
	}
	return &out, nil
}

func (c *CurseForge) file(ctx context.Context, modID, fileID int) (*CurseForgeFile, error) {
	var out CurseForgeFile
	if err := c.get(ctx, "/v1/mods/"+strconv.Itoa(modID)+"/files/"+strconv.Itoa(fileID), &out); err != nil {
		return nil, fmt.Errorf("mod %d file %d: %w", modID, fileID, err)
	}
	return &out, nil
}

func (c *CurseForge) get(ctx context.Context, path string, data any) error {
	base := c.BaseURL
	if base == "" {
		base = defaultCurseForgeAPI
	}
	endpoint, err := url.JoinPath(base, path)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, curseForgeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", c.APIKey)
	client := c.Client
	if client == nil {
		client = defaultCurseForgeClient()
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return errNotFound
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusUnauthorized:
		return errors.New("the CurseForge API key was rejected")
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("CurseForge API returned status %d", res.StatusCode)
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, curseForgeMaxBodyBytes)).Decode(&envelope); err != nil {
		return fmt.Errorf("CurseForge API response: %w", err)
	}
	return json.Unmarshal(envelope.Data, data)
}
