package catalog

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
)

// Base is an image a Dockerfile of the repository builds from (a FROM line or a COPY --from of an image).
type Base struct {
	File  string // path relative to the repository root
	Line  int
	Image string
}

// Dockerfiles returns the Dockerfiles of the repository whose bases are checked: the build contexts of the games
// (games/**/Dockerfile), the own base images (installer/ and bases/<name>/) and the
// game image (cartridge/image/Dockerfile).
func Dockerfiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, name)
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") && rel != "." {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() == "Dockerfile" {
			files = append(files, rel)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

// DockerfileBases returns the images of the FROM lines (and COPY --from=<image>) of a Dockerfile. References to an
// earlier stage of the same Dockerfile, references with build arguments (FROM ${BASE}: the build passes them, and
// they are checked where they are declared) and the empty image scratch are left out.
func DockerfileBases(root string, rel string) ([]Base, error) {
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	stages := map[string]bool{}
	var bases []Base
	add := func(line int, image string) {
		if image == "" || strings.Contains(image, "$") || stages[strings.ToLower(image)] || strings.EqualFold(image, "scratch") {
			return
		}
		bases = append(bases, Base{File: rel, Line: line, Image: image})
	}
	scanner := bufio.NewScanner(f)
	for line := 1; scanner.Scan(); line++ {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "FROM":
			args := fields[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "--") {
				args = args[1:]
			}
			if len(args) == 0 {
				continue
			}
			add(line, args[0])
			if len(args) == 3 && strings.EqualFold(args[1], "AS") {
				stages[strings.ToLower(args[2])] = true
			}
		case "COPY":
			for _, arg := range fields[1:] {
				if from, ok := strings.CutPrefix(arg, "--from="); ok && strings.ContainsAny(from, ":/") {
					add(line, from)
				}
			}
		}
	}
	return bases, scanner.Err()
}

// CheckDockerfileBases checks that every base of the Dockerfiles of the repository is pinned by tag and digest and
// comes from an allowed registry (cartridge.CheckBuildImage), like the images of the definitions. It returns the bases and
// one error line per problem.
func CheckDockerfileBases(root string) ([]Base, []string, error) {
	files, err := Dockerfiles(root)
	if err != nil {
		return nil, nil, err
	}
	var all []Base
	var problems []string
	for _, file := range files {
		bases, err := DockerfileBases(root, file)
		if err != nil {
			return nil, nil, err
		}
		for _, base := range bases {
			if err := cartridge.CheckBuildImage(base.Image); err != nil {
				problems = append(problems, fmt.Sprintf("%s:%d: %v", base.File, base.Line, err))
			}
		}
		all = append(all, bases...)
	}
	return all, problems, nil
}
