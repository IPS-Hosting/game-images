package readme

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
)

// The READMEs of the catalog are generated; CI runs `cartridge readme -check` too.
func TestCatalogReadmesAreCurrent(t *testing.T) {
	files, err := catalog.Files("../../..")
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
			t.Fatal(err)
		}
		existing, _ := os.ReadFile(filepath.Join(filepath.Dir(file), "README.md"))
		if !bytes.Equal(existing, Game(d)) {
			t.Errorf("%s: README not current, run: go run ./cmd/cartridge readme -root ..", d.Short)
		}
	}
}
