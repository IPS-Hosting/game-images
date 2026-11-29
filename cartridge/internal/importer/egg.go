// Package importer converts game server definitions of other catalogs into Cartridge drafts. The output is a starting
// point for a human: everything the converter cannot know (ports, checksums, pinned digests, shell logic) is marked
// with "TODO(import)" comments, and `cartridge check` fails until they are resolved.
package importer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Converter is the name and version recorded in sources[].converter.
const Converter = "cartridge-egg@1"

// Egg is a Pterodactyl (PTDL_v1/v2) or Pelican (PLCN_v1+) egg. config.* are JSON strings in Pterodactyl eggs and
// objects in Pelican eggs; flexJSON accepts both.
type Egg struct {
	Meta struct {
		Version string `json:"version"`
	} `json:"meta"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	DockerImages map[string]string `json:"docker_images"`
	Startup      string            `json:"startup"`
	Config       struct {
		Files   flexJSON `json:"files"`
		Startup flexJSON `json:"startup"`
		Stop    string   `json:"stop"`
	} `json:"config"`
	Scripts struct {
		Installation struct {
			Script    string `json:"script"`
			Container string `json:"container"`
		} `json:"installation"`
	} `json:"scripts"`
	Variables []Variable `json:"variables"`
}

// Variable is an egg variable (an environment variable of the server).
type Variable struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	EnvVariable  string   `json:"env_variable"`
	DefaultValue string   `json:"default_value"`
	UserViewable bool     `json:"user_viewable"`
	UserEditable bool     `json:"user_editable"`
	Rules        flexRule `json:"rules"`
}

// flexJSON is a JSON value that may be wrapped in a string.
type flexJSON json.RawMessage

func (f *flexJSON) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		if strings.TrimSpace(text) == "" {
			*f = nil
			return nil
		}
		*f = flexJSON(text)
		return nil
	}
	*f = append(flexJSON(nil), data...)
	return nil
}

// flexRule is a Laravel validation rule string ("required|string|max:20") or a list of rules (Pelican).
type flexRule []string

func (f *flexRule) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*f = strings.Split(text, "|")
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	*f = list
	return nil
}

// Options of a conversion.
type Options struct {
	// Short is the game short; default: derived from the egg name.
	Short string
	// Ref is the upstream reference recorded in sources[].ref (e.g. pelican-eggs/games-steamcmd@<sha>:valheim/egg.json).
	Ref string
	// License is the SPDX id of the upstream license (default MIT, the license of the Pelican egg repositories).
	License string
}

// Result of a conversion.
type Result struct {
	Short string
	YAML  []byte
	// TODOs lists what a human has to resolve, also written as comments into the YAML.
	TODOs []string
}

var (
	shortInvalid = regexp.MustCompile(`[^a-z0-9]+`)
	validShort   = regexp.MustCompile(`^[a-z][a-z0-9]{0,31}$`)
	placeholder  = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.]+)\s*\}\}`)
	appUpdate    = regexp.MustCompile(`app_update\s+(\$\{?[A-Z_]+\}?|\d+)`)
	shellSyntax  = regexp.MustCompile("[$;&|<>`()'\"\\\\*?]")
)

// ParseEgg decodes an egg.
func ParseEgg(data []byte) (*Egg, error) {
	var egg Egg
	if err := json.Unmarshal(data, &egg); err != nil {
		return nil, fmt.Errorf("not an egg: %w", err)
	}
	if egg.Name == "" || egg.Startup == "" {
		return nil, fmt.Errorf("not an egg: name and startup are required")
	}
	return &egg, nil
}

// ConvertEgg converts an egg into a Cartridge draft.
func ConvertEgg(egg *Egg, opts Options) (*Result, error) {
	c := &converter{egg: egg, keys: map[string]string{}, constants: map[string]string{}}
	c.short = opts.Short
	if c.short == "" {
		c.short = strings.Trim(shortInvalid.ReplaceAllString(strings.ToLower(egg.Name), ""), "")
		if len(c.short) > 32 {
			c.short = c.short[:32]
		}
	}
	if !validShort.MatchString(c.short) {
		return nil, fmt.Errorf("cannot derive a short from %q, pass -short", egg.Name)
	}
	license := opts.License
	if license == "" {
		license = "MIT"
	}
	for _, v := range egg.Variables {
		switch {
		case v.EnvVariable == "":
		case !v.UserEditable && !v.UserViewable:
			// Hidden, fixed values (e.g. SRCDS_APPID) are constants, not settings.
			c.constants[v.EnvVariable] = v.DefaultValue
		default:
			c.keys[v.EnvVariable] = settingKey(v.EnvVariable)
		}
	}

	c.line("# %s: imported from an egg by `cartridge import egg` (%s).", egg.Name, Converter)
	c.line("# Resolve every TODO(import), then: cartridge check, cartridge catalog generate, cartridge test.")
	c.line("apiVersion: 1")
	c.line("")
	c.line("short: %s", c.short)
	c.line("name: %s", quote(egg.Name))
	if desc := strings.TrimSpace(egg.Description); desc != "" {
		c.line("description: %s", quote(firstParagraph(desc)))
	}
	c.line("")
	c.line("sources:")
	c.line("  - kind: egg")
	ref := opts.Ref
	if ref == "" {
		ref = "TODO"
		c.todo("sources[0].ref: record the upstream repository, commit and file (pelican-eggs/<repo>@<sha>:<path>)")
	}
	c.line("    ref: %s", quote(ref))
	c.line("    license: %s", license)
	c.line("    converter: %s", Converter)
	c.line("")
	c.run()
	c.install()
	c.ports()
	c.settings()
	c.config()
	c.line("")
	c.line("requirements:")
	c.todo("requirements: measure with cartridge test (RAM, disk)")
	c.line("  minCpuThreads: 1")
	c.line("  minRam: 1024")
	c.line("  minDiskspace: 5")
	c.line("")
	c.line("# Standalone image ipshosting/%s (SPEC §10).", c.short)
	c.line("build:")
	c.line("  base: %s", quote(c.image))

	out := c.b.String()
	sum := sha256.Sum256([]byte(out))
	out = strings.Replace(out, "    converter: "+Converter+"\n", "    converter: "+Converter+"\n    importedSha256: "+hex.EncodeToString(sum[:])+"\n", 1)
	return &Result{Short: c.short, YAML: []byte(out), TODOs: c.todos}, nil
}

type converter struct {
	egg   *Egg
	short string
	image string
	keys  map[string]string // env variable → setting key
	// constants are hidden variables with a fixed value.
	constants map[string]string
	b         strings.Builder
	todos     []string
	// gamePort is the identifier of the main port.
	gamePort string
}

func (c *converter) line(format string, args ...any) {
	fmt.Fprintf(&c.b, format+"\n", args...)
}

func (c *converter) todo(text string) {
	c.todos = append(c.todos, text)
	c.line("# TODO(import): %s", text)
}

func (c *converter) run() {
	c.gamePort = "game"
	names := make([]string, 0, len(c.egg.DockerImages))
	for name := range c.egg.DockerImages {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > 0 {
		c.image = c.egg.DockerImages[names[0]]
	}
	c.line("run:")
	if len(names) > 1 {
		c.todo(fmt.Sprintf("the egg offers %d images (%s); use run.imageVariants with build.variants or pick one", len(names), strings.Join(names, ", ")))
	}
	if !strings.Contains(c.image, "@sha256:") {
		c.todo("pin the image by digest (image:tag@sha256:...)")
	}
	c.line("  image: %s", quote(c.image))
	c.line("  dataPath: /home/container")
	c.line("  tmpfs: [/tmp]")

	startup := strings.TrimSpace(c.egg.Startup)
	if !shellSyntax.MatchString(placeholder.ReplaceAllString(startup, "x")) {
		c.line("  exec:")
		for _, field := range strings.Fields(startup) {
			c.line("    - %s", quote(c.template(field)))
		}
	} else {
		// Like the yolks entrypoint: {{VAR}} becomes ${VAR}, the variables come in as environment.
		used := c.envOf(startup)
		if len(used) > 0 {
			c.line("  env:")
			for _, name := range used {
				c.line("    %s: %s", name, quote(c.template("{{"+name+"}}")))
			}
		}
		c.todo("run.shell: review the shell logic of the egg startup; exec a single process as the last command")
		c.line("  shell: |")
		c.line("    exec %s", placeholder.ReplaceAllString(startup, "$${$1}"))
	}
	c.line("  console:")
	c.line("    via: stdin")
	c.stop()
	c.ready()
	c.line("")
}

func (c *converter) stop() {
	c.line("  stop:")
	switch stop := strings.TrimSpace(c.egg.Config.Stop); stop {
	case "^C", "^^C", "":
		c.line("    via: signal")
		c.line("    signal: SIGINT")
	case "^X":
		c.line("    via: signal")
		c.line("    signal: SIGTERM")
	default:
		c.line("    via: command")
		c.line("    command: %s", quote(stop))
	}
	c.line("    timeoutSeconds: 60")
}

func (c *converter) ready() {
	var startup struct {
		Done any `json:"done"`
	}
	if len(c.egg.Config.Startup) == 0 || json.Unmarshal(c.egg.Config.Startup, &startup) != nil || startup.Done == nil {
		c.todo("run.ready: the egg has no startup.done; add the console line that marks the server as ready")
		return
	}
	var done []string
	switch value := startup.Done.(type) {
	case string:
		done = []string{value}
	case []any:
		for _, entry := range value {
			if text, ok := entry.(string); ok {
				done = append(done, text)
			}
		}
	}
	if len(done) == 0 {
		return
	}
	for i := range done {
		done[i] = regexp.QuoteMeta(done[i])
	}
	c.line("  ready:")
	c.line("    pattern: %s", quote(strings.Join(done, "|")))
}

func (c *converter) install() {
	script := c.egg.Scripts.Installation.Script
	if strings.TrimSpace(script) == "" {
		return
	}
	c.line("install:")
	if match := appUpdate.FindStringSubmatch(script); match != nil {
		appID := match[1]
		if !isDigits(appID) {
			name := strings.Trim(appID, "${}")
			appID = ""
			if value := c.constants[name]; isDigits(value) {
				appID = value
			}
			for _, v := range c.egg.Variables {
				if v.EnvVariable == name && isDigits(v.DefaultValue) {
					appID = v.DefaultValue
				}
			}
		}
		if appID != "" {
			c.todo("install: the egg script also does other steps; port what the server needs beyond steamcmd (script stage or hooks)")
			c.line("  - kind: steamcmd")
			c.line("    appId: %s", appID)
			c.line("")
			return
		}
	}
	c.todo("install: review the converted egg script; downloads need a download stage with sha256 or a checked source")
	c.line("  - kind: script")
	if used := c.envOf(script); len(used) > 0 {
		c.line("    env:")
		for _, name := range used {
			c.line("      %s: %s", name, quote(c.template("{{"+name+"}}")))
		}
	}
	c.line("    shell: |")
	converted := strings.ReplaceAll(script, "/mnt/server", "$IPS_DATA_PATH")
	for _, line := range strings.Split(strings.ReplaceAll(converted, "\r\n", "\n"), "\n") {
		c.line("      %s", strings.TrimRight(line, " \t"))
	}
	c.line("")
}

func (c *converter) ports() {
	c.line("ports:")
	c.todo("ports: the egg does not declare ports; check protocol, default and further ports (query, rcon)")
	c.line("  - { identifier: game, protocol: UDP, default: 27015, group: 0 }")
	c.line("")
}

func (c *converter) settings() {
	var editable []Variable
	for _, v := range c.egg.Variables {
		if _, ok := c.keys[v.EnvVariable]; ok {
			editable = append(editable, v)
		}
	}
	if len(editable) == 0 {
		return
	}
	c.line("settings:")
	for _, v := range editable {
		rules := map[string]string{}
		for _, rule := range v.Rules {
			name, arg, _ := strings.Cut(strings.TrimSpace(rule), ":")
			rules[name] = arg
		}
		kind := "STRING"
		switch {
		case hasRule(rules, "boolean"):
			kind = "BOOLEAN"
		case hasRule(rules, "in"):
			kind = "STRINGENUM"
		case hasRule(rules, "numeric") || hasRule(rules, "integer"):
			kind = "NUMBER"
		case strings.Contains(v.EnvVariable, "PASS") || strings.Contains(v.EnvVariable, "TOKEN") || strings.Contains(v.EnvVariable, "SECRET"):
			kind = "HIDDENSTRING"
		}
		c.line("  - key: %s", c.keys[v.EnvVariable])
		c.line("    name: %s", quote(v.Name))
		if desc := strings.TrimSpace(v.Description); desc != "" {
			c.line("    description: %s", quote(firstParagraph(desc)))
		}
		c.line("    type: %s", kind)
		value := v.DefaultValue
		if kind == "BOOLEAN" {
			value = boolValue(value)
		}
		if value != "" {
			c.line("    default: %s", quote(value))
		}
		var validation []string
		if hasRule(rules, "required") {
			validation = append(validation, "required: true")
		}
		if hasRule(rules, "integer") {
			validation = append(validation, "integer: true")
		}
		if max := rules["max"]; max != "" && isDigits(max) {
			if kind == "NUMBER" {
				validation = append(validation, "max: "+max)
			} else if kind != "BOOLEAN" && kind != "STRINGENUM" {
				validation = append(validation, "maxLength: "+max)
			}
		}
		if min := rules["min"]; min != "" && isDigits(min) && kind == "NUMBER" {
			validation = append(validation, "min: "+min)
		}
		if len(validation) > 0 {
			c.line("    validation: { %s }", strings.Join(validation, ", "))
		}
		if kind == "STRINGENUM" {
			c.line("    values:")
			for _, option := range strings.Split(rules["in"], ",") {
				c.line("      - { value: %s }", quote(strings.TrimSpace(option)))
			}
		}
		if !v.UserEditable {
			c.line("    userEditable: false")
		}
	}
	c.line("")
	c.todo("settings: add German texts ({ de: ..., en: ... }) and categories")
}

func (c *converter) config() {
	if len(c.egg.Config.Files) == 0 {
		return
	}
	var files map[string]struct {
		Parser string         `json:"parser"`
		Find   map[string]any `json:"find"`
	}
	if err := json.Unmarshal(c.egg.Config.Files, &files); err != nil || len(files) == 0 {
		return
	}
	formats := map[string]string{"properties": "properties", "ini": "ini", "json": "json", "yaml": "yaml", "xml": "xml", "file": "lines"}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	c.line("config:")
	for _, path := range paths {
		file := files[path]
		format, ok := formats[file.Parser]
		if !ok {
			c.todo(fmt.Sprintf("config %s: unsupported egg parser %q", path, file.Parser))
			continue
		}
		if file.Parser == "file" {
			c.todo(fmt.Sprintf("config %s: the egg replaces whole lines by prefix; check the lines format", path))
		}
		c.line("  - path: %s", quote(strings.TrimPrefix(path, "/")))
		c.line("    format: %s", format)
		keys := make([]string, 0, len(file.Find))
		for key := range file.Find {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		c.line("    values:")
		for _, key := range keys {
			value, ok := file.Find[key].(string)
			if !ok {
				c.todo(fmt.Sprintf("config %s: %s has a nested replacement; convert it by hand", path, key))
				continue
			}
			c.line("      %s: %s", quote(key), quote(c.template(value)))
		}
	}
}

// template converts egg placeholders to Cartridge templates.
func (c *converter) template(text string) string {
	return placeholder.ReplaceAllStringFunc(text, func(match string) string {
		name := placeholder.FindStringSubmatch(match)[1]
		name = strings.TrimPrefix(name, "server.build.env.")
		switch name {
		case "SERVER_PORT", "server.build.default.port":
			return `{{ (.Port "` + c.gamePort + `").Container }}`
		case "SERVER_MEMORY", "server.build.memory":
			return "{{ .Server.RamMB }}"
		case "SERVER_IP", "server.build.default.ip", "config.docker.interface":
			return "0.0.0.0"
		}
		if key, ok := c.keys[name]; ok {
			return `{{ .Setting "` + key + `" }}`
		}
		if value, ok := c.constants[name]; ok {
			return value
		}
		c.todo(fmt.Sprintf("unknown egg placeholder %s", match))
		return match
	})
}

// envOf returns the variables and server placeholders that text uses ({{VAR}}, ${VAR}, $VAR), sorted.
func (c *converter) envOf(text string) []string {
	seen := map[string]bool{}
	for _, match := range placeholder.FindAllStringSubmatch(text, -1) {
		seen[match[1]] = true
	}
	for _, names := range []map[string]string{c.keys, c.constants} {
		for name := range names {
			if strings.Contains(text, "$"+name) || strings.Contains(text, "${"+name+"}") {
				seen[name] = true
			}
		}
	}
	var names []string
	for name := range seen {
		_, constant := c.constants[name]
		if _, ok := c.keys[name]; ok || constant || name == "SERVER_PORT" || name == "SERVER_MEMORY" || name == "SERVER_IP" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// settingKey converts an env variable name (SERVER_NAME) to a setting key (serverName).
func settingKey(env string) string {
	parts := strings.Split(strings.ToLower(env), "_")
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		if b.Len() == 0 {
			if !unicode.IsLetter(rune(part[0])) {
				b.WriteString("v")
			}
			b.WriteString(part)
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

func hasRule(rules map[string]string, name string) bool {
	_, ok := rules[name]
	return ok
}

func boolValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return "1"
	case "":
		return ""
	}
	return "0"
}

func isDigits(text string) bool {
	if text == "" {
		return false
	}
	_, err := strconv.ParseUint(text, 10, 64)
	return err == nil
}

func firstParagraph(text string) string {
	text, _, _ = strings.Cut(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
	return strings.Join(strings.Fields(text), " ")
}

// quote returns a single-quoted YAML scalar.
func quote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "''") + "'"
}
