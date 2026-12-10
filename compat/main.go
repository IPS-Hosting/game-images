// Command compat parses the game definitions with the cartridge module of the oldest ipsd that
// still runs on hosts (the version in go.mod, the one ipsd pins), as that daemon does: Compat
// parsing (SPEC §3.1), and for a definition with warnings the render with default values that
// ipsd needs before it takes such a revision. A definition that it rejects falls back to an
// older revision on those hosts.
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
		if err := parseLikeTheDaemon(game, data); err != nil {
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

// parseLikeTheDaemon parses a definition as ipsd does (game/generic_definition.go of ipsd): Compat
// parsing, and a revision with warnings only counts when it renders with default values. The
// warnings are reported, as a newer field or a raised limit is fine for that daemon.
func parseLikeTheDaemon(game string, data []byte) error {
	d, err := cartridge.ParseWith(data, cartridge.ParseOptions{Compat: true})
	if err != nil {
		return err
	}
	if len(d.Warnings) == 0 {
		return nil
	}
	for _, warning := range d.Warnings {
		fmt.Printf("::warning file=games/%s/game.yaml::the oldest ipsd ignores it: %s\n", game, warning.Error())
	}
	values := cartridge.DefaultValues(d)
	if _, err := cartridge.Render(d, values); err != nil {
		return fmt.Errorf("does not render with the oldest ipsd: %w", err)
	}
	if _, err := cartridge.RenderInstall(d, values, cartridge.InstallOptions{}); err != nil {
		return fmt.Errorf("the install stages do not render with the oldest ipsd: %w", err)
	}
	return nil
}
