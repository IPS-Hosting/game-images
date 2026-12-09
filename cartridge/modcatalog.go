package cartridge

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Sources and kinds of mod catalogs (SPEC §14.3).
const (
	ModCatalogSourceCurseForge = "curseforge"
	ModCatalogSourceModrinth   = "modrinth"
	ModCatalogSourceFTB        = "ftb"
	// ModCatalogSourceSbox are the packages of sbox.game (public.facepunch.com/sbox/package/find).
	ModCatalogSourceSbox = "sbox"

	ModCatalogKindMod     = "mod"
	ModCatalogKindModpack = "modpack"
	// ModCatalogKindGame and ModCatalogKindMap are the games and maps of s&box: packages the server loads by ident.
	ModCatalogKindGame = "game"
	ModCatalogKindMap  = "map"

	// ModCatalogProjectSlug and ModCatalogProjectID say how the project of an install is written to its setting.
	ModCatalogProjectSlug = "slug"
	ModCatalogProjectID   = "id"

	// MaxModCatalogs is the most catalogs of one game.
	MaxModCatalogs = 16
)

var (
	modCatalogSources = []string{ModCatalogSourceCurseForge, ModCatalogSourceModrinth, ModCatalogSourceFTB, ModCatalogSourceSbox}
	modCatalogKinds   = []string{ModCatalogKindMod, ModCatalogKindModpack, ModCatalogKindGame, ModCatalogKindMap}
	// sboxPackageTypes are the package types of sbox.game a catalog can search: the kind of the catalog.
	sboxPackageTypes = []string{ModCatalogKindGame, ModCatalogKindMap}
	modCatalogIDRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
)

// ModCatalogs lists where the panel searches mods or modpacks of a game and which settings it writes when one is
// installed (games/<short>/mod-catalogs.yaml, SPEC §14.3). Like config schemas it is a file for the panel: drivers
// ignore it, it is not part of the game image, and the platform syncs it without a new revision of the definition.
// Adding mod support to a game is a change of game-images only.
type ModCatalogs struct {
	APIVersion int          `yaml:"apiVersion" json:"apiVersion"`
	Catalogs   []ModCatalog `yaml:"catalogs" json:"catalogs"`
}

// ModCatalog is one searchable catalog of a source.
type ModCatalog struct {
	ID         string                `yaml:"id" json:"id"`
	Name       I18n                  `yaml:"name" json:"name"`
	Kind       string                `yaml:"kind" json:"kind"`
	Source     string                `yaml:"source" json:"source"`
	CurseForge *ModCatalogCurseForge `yaml:"curseforge,omitempty" json:"curseforge,omitempty"`
	Modrinth   *ModCatalogModrinth   `yaml:"modrinth,omitempty" json:"modrinth,omitempty"`
	FTB        *struct{}             `yaml:"ftb,omitempty" json:"ftb,omitempty"`
	Sbox       *ModCatalogSbox       `yaml:"sbox,omitempty" json:"sbox,omitempty"`
	Install    ModCatalogInstall     `yaml:"install" json:"install"`
	Uninstall  *ModCatalogUninstall  `yaml:"uninstall,omitempty" json:"uninstall,omitempty"`
}

// ModCatalogCurseForge are the options of a CurseForge catalog.
type ModCatalogCurseForge struct {
	GameID int `yaml:"gameId" json:"gameId"`
	// ClassID limits the catalog to one class of the game (e.g. modpacks). A catalog names it or, explicitly,
	// AllClasses: it never searches all classes of a game with the key of the platform by accident.
	ClassID    int  `yaml:"classId,omitempty" json:"classId,omitempty"`
	AllClasses bool `yaml:"allClasses,omitempty" json:"allClasses,omitempty"`
}

// ModCatalogModrinth are the options of a Modrinth catalog.
type ModCatalogModrinth struct {
	// ProjectType is the Modrinth project type: mod, modpack or plugin.
	ProjectType string `yaml:"projectType" json:"projectType"`
}

// ModCatalogSbox are the options of an sbox.game catalog.
type ModCatalogSbox struct {
	// Type is the package type of sbox.game (the type: filter of the search): game or map, the kind of the catalog.
	Type string `yaml:"type" json:"type"`
}

// ModCatalogInstall says which settings the panel writes when a project of the catalog is installed.
type ModCatalogInstall struct {
	// List is the STRINGLIST setting of a curseforge mods entry that mods of a mod catalog are added to and removed
	// from, one entry per mod (`<modId>`, SPEC §11). Mod catalogs only; they have none of the other fields.
	List *ModCatalogSettingRef `yaml:"list,omitempty" json:"list,omitempty"`
	// Settings are written with these literal values. They also identify the catalog of the installed project: it
	// is the catalog whose settings all have these values. A catalog without settings counts as installed while its
	// project setting has a value; it is independent of the other catalogs (s&box: a game and a map at the same time).
	// Not for mod catalogs.
	Settings map[string]string `yaml:"settings,omitempty" json:"settings,omitempty"`
	// Project gets the project, as slug or id. Every catalog but a mod catalog has one.
	Project *ModCatalogProject `yaml:"project,omitempty" json:"project,omitempty"`
	// Version gets the id of the chosen version. Without it, the newest version is installed on every start.
	Version *ModCatalogSettingRef `yaml:"version,omitempty" json:"version,omitempty"`
	// GameVersion gets the game version of the chosen version (e.g. the Minecraft version of a modpack).
	GameVersion *ModCatalogSettingRef `yaml:"gameVersion,omitempty" json:"gameVersion,omitempty"`
	// ServerPack is a STRINGLIST setting of a curseforge mods entry of the definition (SPEC §11): the panel writes the
	// server pack file of the chosen version into it as `<modId>:<fileId>`. The platform resolves it with its own key
	// and the driver downloads it before the start, so the game server needs no key of the customer.
	ServerPack *ModCatalogSettingRef `yaml:"serverPack,omitempty" json:"serverPack,omitempty"`
	// APIKey is a HIDDENSTRING that the panel asks for when it is empty: the game server downloads the project with
	// the key of the customer (CurseForge). The key of the platform never reaches a game server.
	APIKey *ModCatalogSettingRef `yaml:"apiKey,omitempty" json:"apiKey,omitempty"`
}

// ModCatalogProject is the setting of the project and how the project is written to it.
type ModCatalogProject struct {
	Setting string `yaml:"setting" json:"setting"`
	Value   string `yaml:"value" json:"value"`
}

// ModCatalogSettingRef names a setting.
type ModCatalogSettingRef struct {
	Setting string `yaml:"setting" json:"setting"`
}

// ModCatalogUninstall says which settings the panel writes when the installed project is removed.
type ModCatalogUninstall struct {
	Settings map[string]string `yaml:"settings" json:"settings"`
	// GameVersion gets the game version of the removed project (install.gameVersion), so that the game stays on the
	// version of its world instead of a newer one that converts it.
	GameVersion *ModCatalogSettingRef `yaml:"gameVersion,omitempty" json:"gameVersion,omitempty"`
}

// ParseModCatalogs decodes a mod catalog file strictly (unknown fields are rejected) and checks it on its own;
// CheckModCatalogs checks it against the definition of its game.
func ParseModCatalogs(data []byte) (*ModCatalogs, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, invalid("", "invalid mod catalogs: must be a YAML mapping")
	}
	var typeErrs []Error
	checkNodeTypes(root.Content[0], reflect.TypeFor[ModCatalogs](), "", &typeErrs)
	if len(typeErrs) > 0 {
		return nil, &ValidationError{Errors: typeErrs}
	}
	var catalogs ModCatalogs
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&catalogs); err != nil {
		return nil, invalid("", "invalid mod catalogs: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalid("", "expected a single YAML document")
	}
	if errs := catalogs.validate(); len(errs) > 0 {
		return nil, &ValidationError{Errors: errs}
	}
	return &catalogs, nil
}

func (c *ModCatalogs) validate() []Error {
	var errs []Error
	add := func(at string, format string, args ...any) {
		errs = append(errs, Error{Path: at, Message: fmt.Sprintf(format, args...)})
	}
	if c.APIVersion != APIVersion {
		add("/apiVersion", "must be %d", APIVersion)
	}
	if len(c.Catalogs) == 0 || len(c.Catalogs) > MaxModCatalogs {
		add("/catalogs", "1 to %d catalogs", MaxModCatalogs)
	}
	ids := map[string]bool{}
	for i, catalog := range c.Catalogs {
		at := fmt.Sprintf("/catalogs/%d", i)
		if !modCatalogIDRe.MatchString(catalog.ID) {
			add(at+"/id", "must match %s", modCatalogIDRe)
		} else if ids[catalog.ID] {
			add(at+"/id", "%q is used twice", catalog.ID)
		}
		ids[catalog.ID] = true
		if strings.TrimSpace(catalog.Name.De) == "" || strings.TrimSpace(catalog.Name.En) == "" ||
			utf8.RuneCountInString(catalog.Name.De) > 64 || utf8.RuneCountInString(catalog.Name.En) > 64 {
			add(at+"/name", "needs de and en, at most 64 characters")
		}
		if !slices.Contains(modCatalogKinds, catalog.Kind) {
			add(at+"/kind", "must be one of %s", strings.Join(modCatalogKinds, ", "))
		}
		if !slices.Contains(modCatalogSources, catalog.Source) {
			add(at+"/source", "must be one of %s", strings.Join(modCatalogSources, ", "))
		}
		// Exactly the options object of the source.
		options := map[string]bool{
			ModCatalogSourceCurseForge: catalog.CurseForge != nil,
			ModCatalogSourceModrinth:   catalog.Modrinth != nil,
			ModCatalogSourceFTB:        catalog.FTB != nil,
			ModCatalogSourceSbox:       catalog.Sbox != nil,
		}
		for source, present := range options {
			if present != (source == catalog.Source) {
				add(at+"/"+source, "is required for source %s and only allowed there", source)
			}
		}
		if cf := catalog.CurseForge; cf != nil && (cf.GameID <= 0 || cf.ClassID < 0 || (cf.ClassID > 0) == cf.AllClasses) {
			add(at+"/curseforge", "gameId must be positive, and exactly one of classId (positive) or allClasses: true")
		}
		if mr := catalog.Modrinth; mr != nil && !slices.Contains([]string{"mod", "modpack", "plugin"}, mr.ProjectType) {
			add(at+"/modrinth/projectType", "must be mod, modpack or plugin")
		}
		if catalog.Source == ModCatalogSourceFTB && catalog.Kind != ModCatalogKindModpack {
			add(at+"/kind", "FTB has modpacks only")
		}
		if sb := catalog.Sbox; sb != nil {
			if !slices.Contains(sboxPackageTypes, sb.Type) {
				add(at+"/sbox/type", "must be one of %s", strings.Join(sboxPackageTypes, ", "))
			} else if catalog.Kind != sb.Type {
				add(at+"/kind", "must be the package type of the catalog (%s)", sb.Type)
			}
		} else if catalog.Kind == ModCatalogKindGame || catalog.Kind == ModCatalogKindMap {
			add(at+"/kind", "games and maps are packages of sbox.game")
		}
		install := catalog.Install
		if catalog.Kind == ModCatalogKindMod {
			// Mods go into a list of a mods entry, several at once; nothing else is written.
			if install.List == nil {
				add(at+"/install/list", "mod catalogs install into a list setting")
			}
			if catalog.Source != ModCatalogSourceCurseForge {
				add(at+"/source", "mod catalogs are CurseForge only, the source of the mods entries")
			}
			if len(install.Settings) > 0 || install.Project != nil || install.Version != nil || install.GameVersion != nil ||
				install.ServerPack != nil || install.APIKey != nil || catalog.Uninstall != nil {
				add(at+"/install", "mod catalogs only have install.list")
			}
			continue
		}
		if install.List != nil {
			add(at+"/install/list", "only mod catalogs install into a list")
		}
		if install.Project == nil {
			add(at+"/install/project", "the catalog names the setting of the project")
		} else {
			if install.Project.Value != ModCatalogProjectSlug && install.Project.Value != ModCatalogProjectID {
				add(at+"/install/project/value", "must be slug or id")
			}
			if install.Project.Value == ModCatalogProjectSlug && catalog.Source == ModCatalogSourceFTB {
				add(at+"/install/project/value", "FTB modpacks have no slug")
			}
			// The ident (org.package) is what the s&box server loads.
			if install.Project.Value == ModCatalogProjectID && catalog.Source == ModCatalogSourceSbox {
				add(at+"/install/project/value", "sbox.game packages are installed by their ident (slug)")
			}
		}
		if install.Version != nil && catalog.Source == ModCatalogSourceSbox {
			add(at+"/install/version", "the s&box server always loads the newest revision of a package")
		}
		if install.ServerPack != nil && (catalog.Source != ModCatalogSourceCurseForge || catalog.Kind != ModCatalogKindModpack) {
			add(at+"/install/serverPack", "only CurseForge modpacks have server packs")
		}
		if install.APIKey != nil && catalog.Source != ModCatalogSourceCurseForge {
			add(at+"/install/apiKey", "only CurseForge needs a key")
		}
	}
	return errs
}

// CheckModCatalogs checks mod catalogs against the definition of their game: every setting exists, the literal values
// are valid values of their settings, the settings of a reference have a fitting type, and no two catalogs have the
// same install settings (they identify the installed catalog).
func CheckModCatalogs(c *ModCatalogs, d *Definition) []Error {
	var errs []Error
	add := func(at string, format string, args ...any) {
		errs = append(errs, Error{Path: at, Message: fmt.Sprintf(format, args...)})
	}
	setting := func(at, key string, types ...string) *Setting {
		s := d.Setting(key)
		switch {
		case s == nil:
			add(at, "%s is not a setting of the definition", key)
		case len(types) > 0 && !slices.Contains(types, s.Type):
			add(at, "%s must be of type %s", key, strings.Join(types, " or "))
		}
		return s
	}
	values := func(at string, settings map[string]string) string {
		keys := make([]string, 0, len(settings))
		for key := range settings {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var signature []string
		for _, key := range keys {
			if s := setting(at+"/"+key, key); s != nil {
				if err := ValidateValue(*s, settings[key]); err != nil {
					add(at+"/"+key, "%v", err)
				}
			}
			signature = append(signature, key+"="+settings[key])
		}
		return strings.Join(signature, "\n")
	}
	for i, catalog := range c.Catalogs {
		at := fmt.Sprintf("/catalogs/%d/install", i)
		if ref := catalog.Install.List; ref != nil {
			// The driver installs the mods only when a curseforge mods entry of the same game carries the list.
			if setting(at+"/list/setting", ref.Setting, SettingStringList) != nil && !carriesModSetting(d, ref.Setting, catalog.CurseForge) {
				add(at+"/list/setting", "%s must be a setting of a curseforge mods entry with the gameId of the catalog", ref.Setting)
			}
		}
		if catalog.Install.Project == nil {
			// Mod catalogs (checked by ParseModCatalogs): no project, no install settings.
			continue
		}
		values(at+"/settings", catalog.Install.Settings)
		// The installed catalog is the one whose install settings all have their values: a catalog whose settings are
		// part of those of another would match when the other is installed. Mod catalogs have none.
		for j, other := range c.Catalogs {
			if i == j || other.Install.Project == nil {
				continue
			}
			if len(catalog.Install.Settings) > 0 && containsSettings(other.Install.Settings, catalog.Install.Settings) {
				add(at+"/settings", "the settings are part of those of catalog %s: the installed catalog could not be told apart", other.ID)
			}
			// A catalog without settings is installed while its project setting has a value: no other catalog may
			// write a project into that setting.
			if len(catalog.Install.Settings) == 0 && other.Install.Project.Setting == catalog.Install.Project.Setting {
				add(at+"/project/setting", "%s is also the project setting of catalog %s: a catalog without settings needs a project setting of its own", catalog.Install.Project.Setting, other.ID)
			}
		}
		// Every setting has one role: a literal install setting, the project, the version, the game version or the key.
		// In a fixed order, so that an error always names the same pair.
		roles := map[string]string{}
		for key := range catalog.Install.Settings {
			roles[key] = "settings"
		}
		for _, entry := range []struct{ role, ref string }{
			{"project", catalog.Install.Project.Setting},
			{"version", settingRef(catalog.Install.Version)},
			{"gameVersion", settingRef(catalog.Install.GameVersion)},
			{"apiKey", settingRef(catalog.Install.APIKey)},
			{"serverPack", settingRef(catalog.Install.ServerPack)},
		} {
			if entry.ref == "" {
				continue
			}
			if other, taken := roles[entry.ref]; taken {
				add(at+"/"+entry.role, "%s is already the setting of %s", entry.ref, other)
			}
			roles[entry.ref] = entry.role
		}
		project := []string{SettingString}
		if catalog.Install.Project.Value == ModCatalogProjectID && catalog.Source != ModCatalogSourceModrinth {
			project = append(project, SettingNumber)
		}
		setting(at+"/project/setting", catalog.Install.Project.Setting, project...)
		if ref := catalog.Install.Version; ref != nil {
			types := []string{SettingString}
			if catalog.Source != ModCatalogSourceModrinth {
				types = append(types, SettingNumber)
			}
			setting(at+"/version/setting", ref.Setting, types...)
		}
		if ref := catalog.Install.GameVersion; ref != nil {
			setting(at+"/gameVersion/setting", ref.Setting, SettingString)
		}
		if ref := catalog.Install.APIKey; ref != nil {
			setting(at+"/apiKey/setting", ref.Setting, SettingHiddenString)
		}
		if ref := catalog.Install.ServerPack; ref != nil {
			// The driver installs it only when a curseforge mods entry of the same game carries the setting.
			if setting(at+"/serverPack/setting", ref.Setting, SettingStringList) != nil && !carriesModSetting(d, ref.Setting, catalog.CurseForge) {
				add(at+"/serverPack/setting", "%s must be a setting of a curseforge mods entry with gameId %d", ref.Setting, catalog.CurseForge.GameID)
			}
		}
		if catalog.Uninstall != nil {
			uninstallAt := fmt.Sprintf("/catalogs/%d/uninstall", i)
			values(uninstallAt+"/settings", catalog.Uninstall.Settings)
			if ref := catalog.Uninstall.GameVersion; ref != nil {
				switch {
				case catalog.Install.GameVersion == nil:
					add(uninstallAt+"/gameVersion", "needs install.gameVersion, which holds the game version to keep")
				case catalog.Uninstall.Settings[ref.Setting] != "":
					add(uninstallAt+"/gameVersion", "%s is already a setting of uninstall.settings", ref.Setting)
				default:
					setting(uninstallAt+"/gameVersion/setting", ref.Setting, SettingString)
				}
			}
		}
	}
	return errs
}

// containsSettings reports whether all settings of part have the same values in all.
func containsSettings(all, part map[string]string) bool {
	for key, value := range part {
		if other, ok := all[key]; !ok || other != value {
			return false
		}
	}
	return true
}

func settingRef(ref *ModCatalogSettingRef) string {
	if ref == nil {
		return ""
	}
	return ref.Setting
}

// carriesModSetting reports whether a curseforge mods entry of the definition installs the setting, for the game of
// the catalog.
func carriesModSetting(d *Definition, key string, cf *ModCatalogCurseForge) bool {
	if cf == nil {
		return false
	}
	for _, entry := range d.Mods {
		if entry.Provider == ModProviderCurseForge && entry.CurseForge != nil && entry.CurseForge.GameID == cf.GameID &&
			slices.Contains(entry.Settings, key) {
			return true
		}
	}
	return false
}
