package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/ips-hosting/game-images/cartridge/integration"
)

// A name can look like the id of another player. The row must get the id that the game wrote.
func TestNamesDoNotReplaceIDs(t *testing.T) {
	for _, test := range []struct{ game, read, text, name, id string }{
		{"scpsl", "online", "List of players (1):\n- evil: 76561198000000001@steam: 76561198099999999@steam", "evil: 76561198000000001@steam", "76561198099999999@steam"},
		{"scpsl", "online", "- Alice: 76561198099999999@steam", "Alice", "76561198099999999@steam"},
		{"sbox", "status", "            evil 76561190000000001 Connected 0:01   76561199999999999   Connected   12:00", "evil 76561190000000001 Connected 0:01", "76561199999999999"},
		{"sbox", "status", "            Alice   76561199999999999   Connected   12:00\n            76561190000000001 Connected 0:01   76561199999999998   Connected   1:00", "Alice", "76561199999999999"},
	} {
		pattern := regexp.MustCompile(loadIntegration(t, test.game).Reads[test.read].Parse.Pattern)
		match := pattern.FindStringSubmatch(test.text)
		if match == nil {
			t.Errorf("%s: %q does not match", test.game, test.text)
			continue
		}
		if name, id := match[pattern.SubexpIndex("name")], match[pattern.SubexpIndex("id")]; name != test.name || id != test.id {
			t.Errorf("%s: got %q with the id %s", test.game, name, id)
		}
	}
}

// The text of a player goes to the console of Factorio as it is: nothing may be read as a command.
func TestFactorioTextIsNoCommand(t *testing.T) {
	var pattern *regexp.Regexp
	for _, action := range loadIntegration(t, "factorio").Actions {
		if action.ID == "say" {
			pattern = regexp.MustCompile(`^(?:` + action.Inputs[0].Pattern + `)$`)
		}
	}
	for text, want := range map[string]bool{"hello /c": true, "/c game.print(1)": false, `\c game.print(1)`: false, " /promote Eve": false} {
		if pattern.MatchString(text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}

func loadIntegration(t *testing.T, game string) *integration.Integration {
	t.Helper()
	root, err := Root(".")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "games", game, "integration.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := integration.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
