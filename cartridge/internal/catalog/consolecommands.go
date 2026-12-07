package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/consolecommands"
)

// Console commands (SPEC §14.2).
const (
	// ConsoleCommandsFile holds the console commands of a game and the shared catalogs it includes.
	ConsoleCommandsFile = "console-commands.yaml"
	// ConsoleCommandsJSONFile is generated from ConsoleCommandsFile with the includes resolved. The platform reads it.
	ConsoleCommandsJSONFile = "console-commands.json"
	// ConsoleCommandCatalogDir is the directory of the shared catalogs, relative to the repository root:
	// <name>.yaml. It is outside games/, which holds only games, so no tool that walks games/*/ sees it.
	ConsoleCommandCatalogDir = "catalogs/console-commands"
)

// ConsoleCommandCatalogs reads and checks the shared catalogs of console commands (catalogs/console-commands/*.yaml)
// of the repository root, by name. A repository without the directory has none.
func ConsoleCommandCatalogs(root string) (map[string]*consolecommands.List, error) {
	dir := filepath.Join(root, filepath.FromSlash(ConsoleCommandCatalogDir))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]*consolecommands.List{}, nil
	}
	if err != nil {
		return nil, err
	}
	catalogs := map[string]*consolecommands.List{}
	for _, entry := range entries {
		at := ConsoleCommandCatalogDir + "/" + entry.Name()
		name, ok := strings.CutSuffix(entry.Name(), ".yaml")
		if entry.IsDir() || !ok || !consolecommands.CatalogNamePattern.MatchString(name) {
			return nil, fmt.Errorf("%s: only shared catalogs <name>.yaml belong here (name %s)", at, consolecommands.CatalogNamePattern)
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		list, err := consolecommands.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", at, err)
		}
		if len(list.Include) > 0 {
			return nil, fmt.Errorf("%s: /include: a shared catalog includes nothing", at)
		}
		catalogs[name] = list
	}
	return catalogs, nil
}

// ConsoleCommands reads the console commands of a game directory (console-commands.yaml), resolves its includes
// with the shared catalogs and returns the generated content of console-commands.json, nil when the game has no
// console commands. Console commands need a console: run.console.via is not none and flags.consoleCommands is not
// false.
func ConsoleCommands(gameDir string, d *cartridge.Definition, catalogs map[string]*consolecommands.List) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(gameDir, ConsoleCommandsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !cartridge.EffectiveFlags(d).ConsoleCommands {
		return nil, fmt.Errorf("%s: the game has no console for commands (run.console.via none or flags.consoleCommands false)", ConsoleCommandsFile)
	}
	list, err := consolecommands.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ConsoleCommandsFile, err)
	}
	commands, err := consolecommands.Resolve(list, catalogs)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ConsoleCommandsFile, err)
	}
	generated := consolecommands.Marshal(commands)
	// The platform validates the file with the JSON schema: the generated file must pass it.
	if err := consolecommands.ValidateJSON(generated); err != nil {
		return nil, fmt.Errorf("%s: %w", ConsoleCommandsJSONFile, err)
	}
	return generated, nil
}

// CheckConsoleCommands checks that console-commands.json of a game directory is current: the content of
// ConsoleCommands, or missing when the game has no console commands.
func CheckConsoleCommands(gameDir string, d *cartridge.Definition, catalogs map[string]*consolecommands.List) error {
	want, err := ConsoleCommands(gameDir, d, catalogs)
	if err != nil {
		return err
	}
	existing, err := os.ReadFile(filepath.Join(gameDir, ConsoleCommandsJSONFile))
	switch {
	case errors.Is(err, fs.ErrNotExist) && want == nil:
		return nil
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	case want == nil:
		return fmt.Errorf("%s: the game has no %s, run: cartridge catalog generate", ConsoleCommandsJSONFile, ConsoleCommandsFile)
	case string(existing) != string(want):
		return fmt.Errorf("%s is not current, run: cartridge catalog generate", ConsoleCommandsJSONFile)
	}
	return nil
}

// UnusedConsoleCommandCatalogs returns the shared catalogs that no game includes, sorted.
func UnusedConsoleCommandCatalogs(root string, catalogs map[string]*consolecommands.List) ([]string, error) {
	files, err := Files(root)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(file), ConsoleCommandsFile))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		list, err := consolecommands.Parse(data)
		if err != nil {
			continue // reported with the game
		}
		for _, name := range list.Include {
			used[name] = true
		}
	}
	var unused []string
	for name := range catalogs {
		if !used[name] {
			unused = append(unused, name)
		}
	}
	sort.Strings(unused)
	return unused, nil
}
