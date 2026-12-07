// Package catalog finds the game definitions of the repository (games/<short>/game.yaml) and resolves the paths that
// the commands of the cartridge tool take.
package catalog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefinitionFile is the file name of a definition.
const DefinitionFile = "game.yaml"

// Files returns the sorted game.yaml files below the repository root.
func Files(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "games", "*", DefinitionFile))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("no games/*/game.yaml found")
	}
	sort.Strings(files)
	return files, nil
}

// NonGames returns the directories below games/ of the repository root without a game.yaml, sorted. games/ holds
// only games: the tools that walk games/*/ take every directory there for a game, so files for several games, such
// as the shared catalogs of console commands, live outside it (ConsoleCommandCatalogDir).
func NonGames(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "games"))
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() && !isFile(filepath.Join(root, "games", entry.Name(), DefinitionFile)) {
			dirs = append(dirs, "games/"+entry.Name())
		}
	}
	return dirs, nil
}

// Root returns the repository root: the first directory from dir upwards that contains games/ and cartridge/.
func Root(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if isDir(filepath.Join(dir, "games")) && isDir(filepath.Join(dir, "cartridge")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("not inside the game-images repository (no directory with games/ and cartridge/ found)")
		}
		dir = parent
	}
}

// Resolve returns the definition files of the arguments: a game.yaml, a directory that contains one, or a directory
// followed by /... for every definition below it (games/...). Without arguments it is the game.yaml of the working
// directory.
func Resolve(args []string) ([]string, error) {
	if len(args) == 0 {
		args = []string{"."}
	}
	var files []string
	seen := map[string]bool{}
	add := func(file string) {
		if !seen[file] {
			seen[file] = true
			files = append(files, file)
		}
	}
	for _, arg := range args {
		if dir, ok := strings.CutSuffix(filepath.ToSlash(arg), "/..."); ok {
			var found []string
			err := filepath.WalkDir(filepath.FromSlash(dir), func(name string, entry os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !entry.IsDir() && entry.Name() == DefinitionFile {
					found = append(found, name)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			if len(found) == 0 {
				return nil, fmt.Errorf("%s: no %s found", arg, DefinitionFile)
			}
			sort.Strings(found)
			for _, file := range found {
				add(file)
			}
			continue
		}
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			add(arg)
			continue
		}
		file := filepath.Join(arg, DefinitionFile)
		if _, err := os.Stat(file); err != nil {
			return nil, fmt.Errorf("%s: no %s (pass a game directory, a %s or games/...)", arg, DefinitionFile, DefinitionFile)
		}
		add(file)
	}
	return files, nil
}

// InCatalog reports whether file is games/<short>/game.yaml of the repository root.
func InCatalog(root string, file string) bool {
	abs, err := filepath.Abs(file)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return len(parts) == 3 && parts[0] == "games" && parts[2] == DefinitionFile
}

func isDir(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}
