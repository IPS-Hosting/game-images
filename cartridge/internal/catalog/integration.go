package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/integration"
	"github.com/ips-hosting/game-images/cartridge/integration/schema"
)

// Game integrations (SPEC §14.4).
const (
	// IntegrationFile holds the integration of a game.
	IntegrationFile = "integration.yaml"
	// IntegrationJSONFile is generated from IntegrationFile with its short forms expanded. The platform reads it.
	IntegrationJSONFile = "integration.json"
)

// LoadIntegration reads and checks the integration of a game directory, nil when the game has none.
func LoadIntegration(gameDir string, d *cartridge.Definition) (*integration.Integration, error) {
	data, err := os.ReadFile(filepath.Join(gameDir, IntegrationFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	i, err := integration.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", IntegrationFile, err)
	}
	if errs := append(integration.Check(i, d), integration.CheckRanks(i)...); len(errs) > 0 {
		return nil, fmt.Errorf("%s: %w", IntegrationFile, &cartridge.ValidationError{Errors: errs})
	}
	return i, nil
}

// Integration returns the generated content of integration.json of a game directory, nil when the game has none.
func Integration(gameDir string, d *cartridge.Definition) ([]byte, error) {
	i, err := LoadIntegration(gameDir, d)
	if err != nil || i == nil {
		return nil, err
	}
	generated := integration.Marshal(i)
	// The platform validates the file with the JSON schema: the generated file must pass it.
	if err := schema.Validate(generated); err != nil {
		return nil, fmt.Errorf("%s: %w", IntegrationJSONFile, err)
	}
	return generated, nil
}

// CheckIntegration checks that integration.json of a game directory is current, or missing like integration.yaml.
func CheckIntegration(gameDir string, d *cartridge.Definition) error {
	want, err := Integration(gameDir, d)
	if err != nil {
		return err
	}
	existing, err := os.ReadFile(filepath.Join(gameDir, IntegrationJSONFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if string(existing) != string(want) {
		return fmt.Errorf("%s is not current, run: cartridge catalog generate", IntegrationJSONFile)
	}
	return nil
}
