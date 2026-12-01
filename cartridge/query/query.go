// Package query holds the result of a game server query (SPEC §12) that every driver fills,
// and the parser of HTTP query responses.
package query

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ips-hosting/game-images/cartridge"
)

// Limits of a query result, so a game server cannot flood the platform.
const (
	MaxPlayerList  = 256
	MaxStringBytes = 128
)

// Result is what a query tells about a running server. Drivers fill what the protocol
// provides: a2s (name, map, version, players with names), minecraft (name, version, players
// with names and UUIDs from the sample), rcon (named groups of the pattern) and http (paths).
type Result struct {
	Name       string   `json:"name,omitempty"`
	Map        string   `json:"map,omitempty"`
	Version    string   `json:"version,omitempty"`
	Players    int      `json:"players"`
	MaxPlayers int      `json:"maxPlayers"`
	PlayerList []Player `json:"playerList,omitempty"`
}

// Player is one player of a query result.
type Player struct {
	Name string `json:"name,omitempty"`
	ID   string `json:"id,omitempty"` // UUID, Steam ID or another stable id, when the game reports one
}

// Clamp applies the limits of a query result.
func (r *Result) Clamp() {
	r.Name, r.Map, r.Version = clampString(r.Name), clampString(r.Map), clampString(r.Version)
	r.Players = clampInt(r.Players, 0, math.MaxUint16)
	r.MaxPlayers = clampInt(r.MaxPlayers, 0, math.MaxUint16)
	if len(r.PlayerList) > MaxPlayerList {
		r.PlayerList = r.PlayerList[:MaxPlayerList]
	}
	for i := range r.PlayerList {
		r.PlayerList[i].Name = clampString(r.PlayerList[i].Name)
		r.PlayerList[i].ID = clampString(r.PlayerList[i].ID)
	}
}

// ParseHTTP reads a JSON query response with the dot paths of the definition. A count
// path that resolves to an array counts its entries; without a players path, the length of the
// player list is the player count.
func ParseHTTP(body []byte, paths *cartridge.QueryPaths) (Result, error) {
	var result Result
	var document any
	if err := json.Unmarshal(body, &document); err != nil {
		return result, fmt.Errorf("invalid query response: %w", err)
	}
	if paths == nil {
		return result, nil
	}
	result.Name = jsonString(document, paths.Name)
	result.Map = jsonString(document, paths.Map)
	result.Version = jsonString(document, paths.Version)
	result.Players = jsonInt(document, paths.Players)
	result.MaxPlayers = jsonInt(document, paths.MaxPlayers)
	if paths.PlayerList != "" {
		list, _ := jsonValue(document, paths.PlayerList).([]any)
		for _, entry := range list {
			player := Player{Name: jsonString(entry, paths.PlayerName), ID: jsonString(entry, paths.PlayerID)}
			if paths.PlayerName == "" && paths.PlayerID == "" {
				// A list of plain strings is a list of names.
				player.Name, _ = entry.(string)
			}
			if player.Name != "" || player.ID != "" {
				result.PlayerList = append(result.PlayerList, player)
			}
		}
		if paths.Players == "" {
			result.Players = len(list)
		}
	}
	result.Clamp()
	return result, nil
}

// jsonValue resolves a dot path (object keys and array indexes).
func jsonValue(document any, dotPath string) any {
	current := document
	for _, key := range strings.Split(dotPath, ".") {
		switch node := current.(type) {
		case map[string]any:
			current = node[key]
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(node) {
				return nil
			}
			current = node[index]
		default:
			return nil
		}
	}
	return current
}

func jsonString(document any, dotPath string) string {
	if dotPath == "" {
		return ""
	}
	switch value := jsonValue(document, dotPath).(type) {
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return ""
}

func jsonInt(document any, dotPath string) int {
	if dotPath == "" {
		return 0
	}
	switch value := jsonValue(document, dotPath).(type) {
	case float64:
		if math.IsNaN(value) {
			return 0
		}
		return int(math.Max(0, math.Min(value, math.MaxUint16)))
	case string:
		n, _ := strconv.Atoi(value)
		return n
	case []any:
		return len(value)
	}
	return 0
}

func clampString(value string) string {
	value = strings.ToValidUTF8(strings.TrimSpace(value), "")
	for len(value) > MaxStringBytes {
		_, size := utf8.DecodeLastRuneInString(value)
		value = value[:len(value)-size]
	}
	return value
}

func clampInt(n, low, high int) int {
	return max(low, min(n, high))
}
