// Command gen writes the JSON files generated from the Go tables (run via go generate in
// the cartridge directory).
package main

import (
	"log"
	"os"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/integration"
)

func main() {
	files := map[string][]byte{
		"schema/categories.v1.json":              cartridge.CategoriesJSON(),
		"integration/schema/integration.v1.json": integration.SchemaJSON(),
	}
	for name, content := range files {
		if err := os.WriteFile(name, content, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
