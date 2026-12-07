package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConsoleCommands(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "games", "example")
	definition := &cartridge.Definition{Short: "example", Run: cartridge.Run{Console: cartridge.Console{Via: cartridge.ConsoleStdin}}}

	catalogs, err := ConsoleCommandCatalogs(root)
	if err != nil || len(catalogs) != 0 {
		t.Fatalf("no catalog directory: %v %v", catalogs, err)
	}
	// Without console-commands.yaml the game has none, and there must be no generated file.
	if data, err := ConsoleCommands(game, definition, catalogs); data != nil || err != nil {
		t.Fatalf("no console commands: %s %v", data, err)
	}
	if err := CheckConsoleCommands(game, definition, catalogs); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(root, ConsoleCommandCatalogDir, "shared.yaml"), "commands: [{ name: status, description: Zeigt den Status. }]\n")
	writeFile(t, filepath.Join(game, ConsoleCommandsFile), "include: [shared]\ncommands: [{ name: say, args: { de: <Nachricht>, en: <message> }, description: { de: Schreibt in den Chat., en: Sends a message. } }]\n")
	if catalogs, err = ConsoleCommandCatalogs(root); err != nil || catalogs["shared"] == nil {
		t.Fatalf("catalogs: %v %v", catalogs, err)
	}
	data, err := ConsoleCommands(game, definition, catalogs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"name": "say"`) || !strings.Contains(string(data), `"name": "status"`) || strings.Contains(string(data), "include") ||
		!strings.Contains(string(data), `"en": "<message>"`) || !strings.Contains(string(data), `"en": "Zeigt den Status."`) {
		t.Fatalf("resolved: %s", data)
	}
	if err := CheckConsoleCommands(game, definition, catalogs); err == nil || !strings.Contains(err.Error(), "not current") {
		t.Fatalf("missing generated file: %v", err)
	}
	writeFile(t, filepath.Join(game, ConsoleCommandsJSONFile), string(data))
	if err := CheckConsoleCommands(game, definition, catalogs); err != nil {
		t.Fatal(err)
	}
	if unused, err := UnusedConsoleCommandCatalogs(root, catalogs); err == nil {
		t.Fatalf("no game.yaml, Files must fail: %v", unused)
	}
	writeFile(t, filepath.Join(game, DefinitionFile), "short: example\n")
	writeFile(t, filepath.Join(root, ConsoleCommandCatalogDir, "other.yaml"), "commands: [{ name: x, description: y }]\n")
	catalogs, _ = ConsoleCommandCatalogs(root)
	if unused, err := UnusedConsoleCommandCatalogs(root, catalogs); err != nil || strings.Join(unused, ",") != "other" {
		t.Fatalf("unused: %v %v", unused, err)
	}

	// A game without a console has no console commands.
	silent := *definition
	silent.Run.Console.Via = cartridge.ConsoleNone
	if _, err := ConsoleCommands(game, &silent, catalogs); err == nil || !strings.Contains(err.Error(), "no console") {
		t.Fatalf("console none: %v", err)
	}
	off := false
	silent = *definition
	silent.Flags.ConsoleCommands = &off
	if _, err := ConsoleCommands(game, &silent, catalogs); err == nil {
		t.Fatal("flags.consoleCommands false: accepted")
	}

	// Unknown includes, a stale or orphaned generated file and broken catalogs are errors.
	writeFile(t, filepath.Join(game, ConsoleCommandsFile), "include: [nope]\n")
	if _, err := ConsoleCommands(game, definition, catalogs); err == nil || !strings.Contains(err.Error(), "unknown catalog nope") {
		t.Fatalf("unknown include: %v", err)
	}
	if err := os.Remove(filepath.Join(game, ConsoleCommandsFile)); err != nil {
		t.Fatal(err)
	}
	if err := CheckConsoleCommands(game, definition, catalogs); err == nil || !strings.Contains(err.Error(), "has no console-commands.yaml") {
		t.Fatalf("orphaned generated file: %v", err)
	}
	for file, content := range map[string]string{
		"nested.yaml": "include: [shared]\n",
		"Bad.yaml":    "commands: [{ name: x, description: y }]\n",
		"broken.yaml": "commands: [{ name: x }]\n",
		"german.yaml": "commands: [{ name: x, description: { de: y } }]\n",
	} {
		name := filepath.Join(root, ConsoleCommandCatalogDir, file)
		writeFile(t, name, content)
		if _, err := ConsoleCommandCatalogs(root); err == nil || !strings.Contains(err.Error(), file) {
			t.Errorf("%s: %v", file, err)
		}
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
}

// TestCatalogConsoleCommands checks the console commands of the repository like cartridge catalog check: every
// catalog is valid and used, and every generated console-commands.json is current.
func TestCatalogConsoleCommands(t *testing.T) {
	root, err := Root(".")
	if err != nil {
		t.Skip("no catalog in this checkout")
	}
	catalogs, err := ConsoleCommandCatalogs(root)
	if err != nil {
		t.Fatal(err)
	}
	unused, err := UnusedConsoleCommandCatalogs(root, catalogs)
	if err != nil || len(unused) > 0 {
		t.Errorf("unused catalogs %v: %v", unused, err)
	}
	if nonGames, err := NonGames(root); err != nil || len(nonGames) > 0 {
		t.Errorf("directories below games/ without a game %v: %v", nonGames, err)
	}
	files, err := Files(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		d, err := cartridge.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if err := CheckConsoleCommands(filepath.Dir(file), d, catalogs); err != nil {
			t.Errorf("%s: %v", d.Short, err)
		}
	}
}

// TestConsoleCommandCatalogLocation checks that the shared catalogs live outside games/ (catalogs/console-commands/),
// that a directory of the old place below games/ is neither a catalog nor a game, and that catalog check reports it.
func TestConsoleCommandCatalogLocation(t *testing.T) {
	if ConsoleCommandCatalogDir != "catalogs/console-commands" || strings.HasPrefix(ConsoleCommandCatalogDir, "games/") {
		t.Fatalf("catalog directory %s", ConsoleCommandCatalogDir)
	}
	root := t.TempDir()
	game := filepath.Join(root, "games", "example")
	writeFile(t, filepath.Join(game, DefinitionFile), "short: example\n")
	writeFile(t, filepath.Join(game, ConsoleCommandsFile), "include: [shared]\n")
	writeFile(t, filepath.Join(root, "catalogs", "console-commands", "shared.yaml"), "commands: [{ name: status, description: { de: Zeigt den Status., en: Shows the status. } }]\n")
	// The old place is no catalog: an include of it is unknown.
	writeFile(t, filepath.Join(root, "games", "console-commands", "old.yaml"), "commands: [{ name: x, description: y }]\n")
	catalogs, err := ConsoleCommandCatalogs(root)
	if err != nil || len(catalogs) != 1 || catalogs["shared"] == nil {
		t.Fatalf("catalogs: %v %v", catalogs, err)
	}
	definition := &cartridge.Definition{Short: "example", Run: cartridge.Run{Console: cartridge.Console{Via: cartridge.ConsoleStdin}}}
	data, err := ConsoleCommands(game, definition, catalogs)
	if err != nil || !strings.Contains(string(data), `"en": "Shows the status."`) {
		t.Fatalf("include resolved from %s: %s %v", ConsoleCommandCatalogDir, data, err)
	}
	writeFile(t, filepath.Join(game, ConsoleCommandsFile), "include: [old]\n")
	if _, err := ConsoleCommands(game, definition, catalogs); err == nil || !strings.Contains(err.Error(), "unknown catalog old") {
		t.Fatalf("include of the old place: %v", err)
	}
	// games/ holds only games: the files of the repository see one game, and the old directory is reported.
	files, err := Files(root)
	if err != nil || len(files) != 1 {
		t.Fatalf("files: %v %v", files, err)
	}
	nonGames, err := NonGames(root)
	if err != nil || strings.Join(nonGames, ",") != "games/console-commands" {
		t.Fatalf("non-games: %v %v", nonGames, err)
	}
	if err := os.RemoveAll(filepath.Join(root, "games", "console-commands")); err != nil {
		t.Fatal(err)
	}
	// A file such as games/COVERS.md is no directory and fine.
	writeFile(t, filepath.Join(root, "games", "COVERS.md"), "# Covers\n")
	if nonGames, err := NonGames(root); err != nil || len(nonGames) != 0 {
		t.Fatalf("non-games: %v %v", nonGames, err)
	}
}
