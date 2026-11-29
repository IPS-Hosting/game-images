// Package catalog finds the game definitions of the repository (games/<short>/game.yaml).
package catalog

import (
	"errors"
	"path/filepath"
	"sort"
)

// Files returns the sorted game.yaml files below the repository root.
func Files(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "games", "*", "game.yaml"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("no games/*/game.yaml found")
	}
	sort.Strings(files)
	return files, nil
}
