package catalog

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

// Files of a game directory next to the definition that the platform shows and that are not part of the game image.
const (
	// CoverFile is the cover of the game (SPEC §2.3).
	CoverFile = "cover.webp"
	// FileSchemaDir holds the file schemas of the game (SPEC §7.5).
	FileSchemaDir = "files"
	// ReadmeFile is generated from the definition.
	ReadmeFile = "README.md"
)

// Limits of a cover.
const (
	MaxCoverSize = 300 << 10
	MinCoverSide = 300
	MaxCoverSide = 2048
)

// InImage reports whether a file of a game directory (rel: its slash path inside the directory) can end up in the
// game image when the directory is the build context. The definition is hashed on its own; the README, the cover and
// the file schemas are for the platform and must not rebuild the image.
func InImage(rel string) bool {
	switch rel {
	case DefinitionFile, ReadmeFile, CoverFile:
		return false
	}
	return filepath.ToSlash(filepath.Dir(rel)) != FileSchemaDir
}

// CheckCover checks the cover of a game directory: a WebP image of at most MaxCoverSize bytes with sides between
// MinCoverSide and MaxCoverSide pixels. A game without a cover is fine.
func CheckCover(gameDir string) error {
	data, err := os.ReadFile(filepath.Join(gameDir, CoverFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) > MaxCoverSize {
		return fmt.Errorf("%s: %d bytes, at most %d", CoverFile, len(data), MaxCoverSize)
	}
	width, height, err := webpSize(data)
	if err != nil {
		return fmt.Errorf("%s: %w", CoverFile, err)
	}
	for _, side := range []int{width, height} {
		if side < MinCoverSide || side > MaxCoverSide {
			return fmt.Errorf("%s: %dx%d pixels, every side must be %d to %d", CoverFile, width, height, MinCoverSide, MaxCoverSide)
		}
	}
	return nil
}

// webpSize reads the canvas size from the header of a WebP file (lossy, lossless or extended).
func webpSize(data []byte) (int, int, error) {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, errors.New("not a WebP image")
	}
	chunk := data[20:]
	switch string(data[12:16]) {
	case "VP8X":
		return int(chunk[4]) | int(chunk[5])<<8 | int(chunk[6])<<16 + 1, int(chunk[7]) | int(chunk[8])<<8 | int(chunk[9])<<16 + 1, nil
	case "VP8 ":
		if chunk[3] != 0x9d || chunk[4] != 0x01 || chunk[5] != 0x2a {
			return 0, 0, errors.New("broken WebP header")
		}
		return int(binary.LittleEndian.Uint16(chunk[6:8]) & 0x3fff), int(binary.LittleEndian.Uint16(chunk[8:10]) & 0x3fff), nil
	case "VP8L":
		if chunk[0] != 0x2f {
			return 0, 0, errors.New("broken WebP header")
		}
		bits := binary.LittleEndian.Uint32(chunk[1:5])
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1, nil
	}
	return 0, 0, errors.New("unknown WebP format")
}

// FileSchemas reads and checks the file schemas of a game directory (files/*.yaml), sorted by file name. Every
// schema passes the JSON schema and cartridge.ParseFileSchema, every path has one schema, and managedBy names a
// setting of the definition.
func FileSchemas(gameDir string, d *cartridge.Definition) ([]*cartridge.FileSchema, error) {
	dir := filepath.Join(gameDir, FileSchemaDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	if len(entries) > cartridge.MaxFileSchemas {
		return nil, fmt.Errorf("%s: at most %d file schemas", FileSchemaDir, cartridge.MaxFileSchemas)
	}
	var schemas []*cartridge.FileSchema
	paths := map[string]string{}
	for _, entry := range entries {
		name := FileSchemaDir + "/" + entry.Name()
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".yaml" {
			return nil, fmt.Errorf("%s: only .yaml file schemas belong here", name)
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		if err := schema.ValidateFileSchema(data); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		parsed, err := cartridge.ParseFileSchema(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if other, taken := paths[parsed.Path]; taken {
			return nil, fmt.Errorf("%s: %s already has the schema %s", name, parsed.Path, other)
		}
		paths[parsed.Path] = name
		for _, category := range parsed.Categories {
			for _, field := range category.Fields {
				if field.ManagedBy != "" && d.Setting(field.ManagedBy) == nil {
					return nil, fmt.Errorf("%s: %s: managedBy %s is not a setting of the definition", name, field.Key, field.ManagedBy)
				}
			}
		}
		schemas = append(schemas, parsed)
	}
	return schemas, nil
}
