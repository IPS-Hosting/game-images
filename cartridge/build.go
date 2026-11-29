package cartridge

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// StandaloneRepository is the Docker Hub namespace of the standalone images: one image ipshosting/<short> per game,
// usable with a single `docker run` and by the platform engine (SPEC §10).
const StandaloneRepository = "ipshosting/"

// DefinitionInImage is where the standalone image carries its game definition.
const DefinitionInImage = "/cartridge/game.yaml"

// Labels of the standalone images.
const (
	// LabelFingerprint holds the build fingerprint (see the cartridge CLI, `images plan`).
	LabelFingerprint = "io.ips-hosting.cartridge.fingerprint"
	// LabelBaseCommand holds the JSON argv (entrypoint + cmd) of the base image. Engines use it for definitions
	// without run.exec and run.shell, because the entrypoint of the standalone image is the cartridge runner.
	LabelBaseCommand = "io.ips-hosting.cartridge.base-command"
)

// Build describes how the standalone image of the game is built. Engines ignore it.
type Build struct {
	// Base is the pinned base image (exactly one of Base and Context).
	Base string `yaml:"base,omitempty" json:"base,omitempty"`
	// Context is the directory with the Dockerfile that builds the base image, relative to the directory of the
	// definition: "." for games/<short>/Dockerfile, or a subdirectory.
	Context string `yaml:"context,omitempty" json:"context,omitempty"`
	// Variants replace Base and Context for definitions with run.imageVariants: one image tag per variant.
	Variants map[string]BuildVariant `yaml:"variants,omitempty" json:"variants,omitempty"`
}

// BuildVariant is the base of one image variant.
type BuildVariant struct {
	Base    string `yaml:"base,omitempty" json:"base,omitempty"`
	Context string `yaml:"context,omitempty" json:"context,omitempty"`
	// Tag is the tag of the variant (e.g. java21); its builds are tagged <tag>-<calver>.
	Tag string `yaml:"tag" json:"tag"`
}

// BuildTarget is one image to build: the image of the game, or one variant of it.
type BuildTarget struct {
	// Variant is the value of the image variant setting ("" without variants).
	Variant string `json:"variant,omitempty"`
	// Tag is the moving tag of the target: "latest" without variants, else the variant tag.
	Tag string `json:"tag"`
	// Default marks the target that also gets the tag latest (the default variant).
	Default bool   `json:"default"`
	Base    string `json:"base,omitempty"`
	Context string `json:"context,omitempty"`
}

// BuildTargets returns the images to build for the definition, the default first.
func BuildTargets(d *Definition) []BuildTarget {
	if d.Build == nil {
		return nil
	}
	if len(d.Build.Variants) == 0 {
		return []BuildTarget{{Tag: "latest", Default: true, Base: d.Build.Base, Context: d.Build.Context}}
	}
	defaultVariant := ""
	if d.Run.ImageVariants != nil {
		if setting := d.Setting(d.Run.ImageVariants.Setting); setting != nil && setting.Default != nil {
			defaultVariant = *setting.Default
		}
	}
	var targets []BuildTarget
	for _, key := range sortedKeys(d.Build.Variants) {
		variant := d.Build.Variants[key]
		target := BuildTarget{Variant: key, Tag: variant.Tag, Default: key == defaultVariant, Base: variant.Base, Context: variant.Context}
		if target.Default {
			targets = append([]BuildTarget{target}, targets...)
		} else {
			targets = append(targets, target)
		}
	}
	return targets
}

// EnvName returns the environment variable that sets a setting in the standalone image: the key in UPPER_SNAKE_CASE
// (serverName → SERVER_NAME, max-players → MAX_PLAYERS). Names that the container runtime, the shell or the image
// already use (HOSTNAME, PATH, IPS_*, ...) get the prefix CARTRIDGE_SETTING_ (hostname → CARTRIDGE_SETTING_HOSTNAME).
func EnvName(key string) string {
	name := upperSnake(key)
	if _, reserved := standaloneEnv[name]; reserved || strings.HasPrefix(name, "CARTRIDGE_") || strings.HasPrefix(name, "IPS_") || strings.HasPrefix(name, "LD_") {
		return "CARTRIDGE_SETTING_" + name
	}
	return name
}

func upperSnake(key string) string {
	var b strings.Builder
	runes := []rune(key)
	for i, r := range runes {
		switch {
		case r == '.' || r == '-' || r == '_':
			b.WriteByte('_')
		case unicode.IsUpper(r):
			if i > 0 && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1]) ||
				(i+1 < len(runes) && unicode.IsUpper(runes[i-1]) && unicode.IsLower(runes[i+1]))) {
				b.WriteByte('_')
			}
			b.WriteRune(r)
		default:
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// PortEnvName returns the environment variable that moves a port in the standalone image.
func PortEnvName(identifier string) string {
	return "CARTRIDGE_PORT_" + strings.ToUpper(identifier)
}

// standaloneEnv are variables of the container runtime, the shell and the standalone image.
var standaloneEnv = map[string]struct{}{
	"PATH": {}, "HOME": {}, "USER": {}, "SHELL": {}, "TZ": {}, "LANG": {}, "TERM": {}, "HOSTNAME": {}, "PWD": {},
	"SHLVL": {}, "PUID": {}, "PGID": {}, "STEAM_USERNAME": {}, "STEAM_PASSWORD": {}, "CURSEFORGE_API_KEY": {}, "JAVA_HOME": {}, "DISPLAY": {},
	"WINEPREFIX": {}, "WINEARCH": {}, "WINEDEBUG": {}, "STARTUP": {},
}

var buildTagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
var buildContextPattern = regexp.MustCompile(`^(?:\.|[a-z0-9][a-z0-9_-]{0,63})$`)

// BuildContextDir returns the build context of a catalog definition, relative to the repository root.
func BuildContextDir(short string, context string) string {
	return path.Join("games", short, context)
}

// checkBuild validates the build block and the constraints of the standalone image: install stages run inside the
// game image, and every setting needs its own environment variable.
func (v *validator) checkBuild() {
	d := v.definition
	b := d.Build
	if b == nil {
		return
	}
	checkBase := func(at string, base string, context string) {
		switch {
		case (base == "") == (context == ""):
			v.add(at, "needs exactly one of base and context")
		case base != "":
			if err := CheckImage(base); err != nil {
				v.add(at+"/base", "%v", err)
			}
		case !buildContextPattern.MatchString(context):
			v.add(at+"/context", "must be . (the directory of the definition) or a subdirectory of it")
		}
	}
	if d.Run.ImageVariants == nil {
		if len(b.Variants) > 0 {
			v.add("/build/variants", "only for definitions with run.imageVariants")
		}
		checkBase("/build", b.Base, b.Context)
	} else {
		if b.Base != "" || b.Context != "" {
			v.add("/build", "definitions with run.imageVariants declare a base per variant (build.variants)")
		}
		if keys, want := sortedKeys(b.Variants), sortedKeys(d.Run.ImageVariants.Images); strings.Join(keys, ",") != strings.Join(want, ",") {
			v.add("/build/variants", "keys %v must equal the keys of run.imageVariants.images %v", keys, want)
		}
		tags := map[string]string{}
		for _, key := range sortedKeys(b.Variants) {
			variant := b.Variants[key]
			at := "/build/variants/" + key
			checkBase(at, variant.Base, variant.Context)
			switch {
			case !buildTagPattern.MatchString(variant.Tag) || variant.Tag == "latest" || calverPattern.MatchString(variant.Tag):
				v.add(at+"/tag", "invalid variant tag %q", variant.Tag)
			case tags[variant.Tag] != "":
				v.add(at+"/tag", "tag %q is also used by variant %q", variant.Tag, tags[variant.Tag])
			}
			tags[variant.Tag] = key
		}
	}

	// The standalone image runs script stages itself, so a stage image other than the game image cannot work.
	runImages := map[string]bool{d.Run.Image: true}
	if d.Run.ImageVariants != nil {
		for _, image := range d.Run.ImageVariants.Images {
			runImages[image] = true
		}
	}
	for i, stage := range d.Install {
		if stage.Image != "" && !runImages[stage.Image] {
			v.add(fmt.Sprintf("/install/%d/image", i), "with build, a stage image must be the game image (the standalone image runs the stage itself)")
		}
	}

	// run.env may reuse a name (NAME: '{{ .Setting "name" }}'): the game process then gets the rendered value.
	names := map[string]string{}
	for i, setting := range d.Settings {
		name := EnvName(setting.Key)
		at := fmt.Sprintf("/settings/%d/key", i)
		if names[name] != "" {
			v.add(at, "the environment variable %s of the standalone image is also used by %s", name, names[name])
		}
		names[name] = "setting " + setting.Key
	}
}

// calverPattern matches the CalVer build tags of own images.
var calverPattern = regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}(\.\d+)?$`)
