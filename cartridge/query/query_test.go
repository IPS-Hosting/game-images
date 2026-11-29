package query

import (
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

const hytaleQuery = `{
  "Basic": { "Name": "Hytale Server", "Version": "2026.01.10-ab2cd69ff", "MaxPlayers": 100, "CurrentPlayers": 2 },
  "Server": { "Name": "My server", "Version": "2026.01.10-ab2cd69ff", "Patchline": "release", "MaxPlayers": 100 },
  "Universe": { "CurrentPlayers": 2, "DefaultWorld": "default" },
  "Players": [
    { "Name": "Alice", "UUID": "e5c4ef9a-6281-406e-8a71-21028279f547", "World": "default" },
    { "Name": "Bob", "UUID": "0f6a2c43-0d0e-4c43-9e0a-2a1c6e9e3b11", "World": "default" }
  ]
}`

func TestParseHTTPQuery(t *testing.T) {
	result, err := ParseHTTP([]byte(hytaleQuery), &cartridge.QueryPaths{
		Name: "Server.Name", Map: "Universe.DefaultWorld", Version: "Server.Version", MaxPlayers: "Server.MaxPlayers",
		PlayerList: "Players", PlayerName: "Name", PlayerID: "UUID",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "My server" || result.Map != "default" || result.Version != "2026.01.10-ab2cd69ff" ||
		result.Players != 2 || result.MaxPlayers != 100 || len(result.PlayerList) != 2 ||
		result.PlayerList[1] != (Player{Name: "Bob", ID: "0f6a2c43-0d0e-4c43-9e0a-2a1c6e9e3b11"}) {
		t.Fatalf("result %+v", result)
	}

	// Plain string lists, limits and broken input.
	long := strings.Repeat("ä", 100)
	result, err = ParseHTTP([]byte(`{"players":["a","`+long+`",""],"name":"`+long+`"}`), &cartridge.QueryPaths{Name: "name", PlayerList: "players"})
	if err != nil || result.Players != 3 || len(result.PlayerList) != 2 || len(result.Name) > MaxStringBytes || len(result.PlayerList[1].Name) > MaxStringBytes {
		t.Fatalf("limits %+v %v", result, err)
	}
	if _, err := ParseHTTP([]byte(`{`), &cartridge.QueryPaths{}); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}

func TestParseHTTPQueryClampsNumbers(t *testing.T) {
	result, err := ParseHTTP([]byte(`{"p": 1e300, "m": -5}`), &cartridge.QueryPaths{Players: "p", MaxPlayers: "m"})
	if err != nil || result.Players != 65535 || result.MaxPlayers != 0 {
		t.Fatalf("%+v %v", result, err)
	}
}
