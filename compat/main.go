// Command compat parses the game definitions with the cartridge module of the oldest ipsd that
// still runs on hosts (the version in go.mod, the one ipsd pins), as that daemon does: a
// definition that it rejects falls back to an older revision on those hosts (SPEC §3.1).
//
// Usage (from the repository root): go -C compat run . ../games/*/game.yaml
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
)

func main() {
	accepted, err := readAccepted("accepted.txt")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	failed := 0
	for _, file := range os.Args[1:] {
		game := filepath.Base(filepath.Dir(file))
		data, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if _, err := cartridge.Parse(data); err != nil {
			for _, line := range strings.Split(err.Error(), "\n") {
				// Only the accepted problems are warnings: a new one of an accepted game is an error.
				level := "error"
				if isAccepted(line, accepted[game]) {
					level = "warning"
				} else {
					failed++
				}
				fmt.Printf("::%s file=games/%s/game.yaml::the oldest ipsd rejects it: %s\n", level, game, line)
			}
			continue
		}
		if _, ok := accepted[game]; ok {
			fmt.Printf("::warning file=compat/accepted.txt::%s parses with the oldest ipsd again, remove it\n", game)
		}
		fmt.Printf("ok %s\n", game)
	}
	if failed > 0 {
		fmt.Printf("%d definition(s) would not run on hosts with the oldest ipsd, see compat/README.md\n", failed)
		os.Exit(1)
	}
}

// isAccepted returns whether an error line is one of the accepted problems of a game, or the
// heading of a list of decode errors.
func isAccepted(line string, problems []string) bool {
	if len(problems) == 0 {
		return false
	}
	if strings.HasSuffix(line, "errors:") {
		return true
	}
	for _, problem := range problems {
		if strings.Contains(line, problem) {
			return true
		}
	}
	return false
}

// readAccepted reads the accepted problems: "<game> <part of the error message>" per line.
func readAccepted(name string) (map[string][]string, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	accepted := map[string][]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		game, problem, _ := strings.Cut(line, " ")
		if problem = strings.TrimSpace(problem); problem == "" {
			return nil, fmt.Errorf("%s: %q names no problem", name, line)
		}
		accepted[game] = append(accepted[game], problem)
	}
	return accepted, scanner.Err()
}
