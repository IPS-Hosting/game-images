// Package consolecommands parses, checks and resolves the console commands of the games (SPEC §14.2): suggestions
// for the console of the panel, with their arguments and a short description in German and English. They are
// documentation like config schemas: drivers ignore them, they are not part of the game images, and nothing executes
// them. The package is a development tool of the catalog, so a change of it does not rebuild the images.
package consolecommands

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v4"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/ips-hosting/game-images/cartridge"
)

// Limits of console commands.
const (
	// MaxCommands limits the commands of a game after the includes are resolved, and of a shared catalog.
	MaxCommands       = 500
	MaxIncludes       = 8
	MaxAliases        = 8
	MaxName           = 64
	MaxArgs           = 128
	MaxDescription    = 256
	maxCatalogNameLen = 64
)

// APIVersion is the version of the resolved document that the platform reads (games/<short>/console-commands.json).
// It stays 1 with localized texts: no version with plain German texts was ever released to the platform.
const APIVersion = 1

// Categories are the allowed values of Command.Category, in the order the panel shows them. They are keys, not
// texts: the panel translates them. The platform writes them in upper snake case (gameRules is GAME_RULES).
var Categories = []string{"server", "players", "moderation", "chat", "world", "gameRules", "bots"}

// Command is one suggestion for the console.
type Command struct {
	// Name is what is typed, without arguments. Subcommands are part of the name: "whitelist add".
	Name string `yaml:"name" json:"name"`
	// Args is the syntax of the arguments for display, e.g. { de: "<Spieler> [Grund]", en: "<player> [reason]" }.
	Args *cartridge.I18n `yaml:"args,omitempty" json:"args,omitempty"`
	// Description is a short text in German and English.
	Description cartridge.I18n `yaml:"description" json:"description"`
	// Aliases are other names of the same command, e.g. msg for tell.
	Aliases  []string `yaml:"aliases,omitempty" json:"aliases,omitempty"`
	Category string   `yaml:"category,omitempty" json:"category,omitempty"`
}

// List is the source of console commands: the commands of a game (games/<short>/console-commands.yaml) with the
// shared catalogs it includes, or a shared catalog (catalogs/console-commands/<name>.yaml), which includes nothing.
type List struct {
	Include  []string  `yaml:"include,omitempty"`
	Commands []Command `yaml:"commands,omitempty"`
}

// Document is the resolved document that the platform reads (games/<short>/console-commands.json): the commands of
// the game followed by those of its includes, without include.
type Document struct {
	APIVersion      int       `json:"apiVersion"`
	ConsoleCommands []Command `json:"consoleCommands"`
}

var (
	// Words of letters, digits and _.:+- separated by single blanks.
	namePattern = regexp.MustCompile(`^[A-Za-z0-9_.:+-]+( [A-Za-z0-9_.:+-]+)*$`)
	// CatalogNamePattern matches the names of shared catalogs: the file name without .yaml.
	CatalogNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

func invalid(path string, format string, args ...any) *cartridge.ValidationError {
	return &cartridge.ValidationError{Errors: []cartridge.Error{{Path: path, Message: fmt.Sprintf(format, args...)}}}
}

// Parse decodes the console commands of a game or a shared catalog strictly (unknown fields are rejected, every
// value is a string) and checks every entry. Includes are checked by Resolve.
func Parse(data []byte) (*List, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, invalid("", "invalid console commands: must be a YAML mapping")
	}
	// The decoder would take 1 or true for a string, and null for anything.
	var typeErrs []cartridge.Error
	checkStrings(root.Content[0], "", &typeErrs)
	if len(typeErrs) > 0 {
		return nil, &cartridge.ValidationError{Errors: typeErrs}
	}
	var list List
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&list); err != nil {
		return nil, invalid("", "invalid console commands: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalid("", "expected a single YAML document")
	}
	if errs := list.validate(); len(errs) > 0 {
		return nil, &cartridge.ValidationError{Errors: errs}
	}
	return &list, nil
}

// fields are the field names of List, Command and of a localized text (cartridge.I18n).
var fields = []string{"include", "commands", "name", "args", "description", "aliases", "category", "de", "en"}

// checkStrings requires a string for every scalar value below node: every value of the format is a string, and a
// localized text is a string or a mapping of strings.
func checkStrings(node *yaml.Node, at string, errs *[]cartridge.Error) {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			// Unknown fields are left to the decoder, which names them.
			if slices.Contains(fields, node.Content[i].Value) {
				checkStrings(node.Content[i+1], at+"/"+node.Content[i].Value, errs)
			}
		}
	case yaml.SequenceNode:
		for i, child := range node.Content {
			checkStrings(child, fmt.Sprintf("%s/%d", at, i), errs)
		}
	case yaml.ScalarNode:
		if node.Tag != "!!str" {
			*errs = append(*errs, cartridge.Error{Path: at, Message: "must be a string"})
		}
	}
}

func (l *List) validate() []cartridge.Error {
	var errs []cartridge.Error
	add := func(at string, format string, args ...any) {
		errs = append(errs, cartridge.Error{Path: at, Message: fmt.Sprintf(format, args...)})
	}
	if len(l.Include) == 0 && len(l.Commands) == 0 {
		add("", "needs commands or include")
	}
	if len(l.Include) > MaxIncludes {
		add("/include", "at most %d catalogs", MaxIncludes)
	}
	included := map[string]bool{}
	for i, name := range l.Include {
		at := fmt.Sprintf("/include/%d", i)
		switch {
		case !CatalogNamePattern.MatchString(name) || len(name) > maxCatalogNameLen:
			add(at, "must be the name of a shared catalog (%s)", CatalogNamePattern)
		case included[name]:
			add(at, "duplicate catalog %s", name)
		}
		included[name] = true
	}
	if len(l.Commands) > MaxCommands {
		add("/commands", "at most %d commands", MaxCommands)
	}
	names := map[string]string{}
	for i, command := range l.Commands {
		at := fmt.Sprintf("/commands/%d", i)
		for _, err := range command.validate() {
			add(at+err.Path, "%s", err.Message)
		}
		for _, name := range command.names() {
			if other, taken := names[key(name)]; taken {
				add(at, "%s is already the name or an alias of %s", name, other)
			} else {
				names[key(name)] = command.Name
			}
		}
	}
	return errs
}

// validate checks one command. Paths are relative to the command.
func (c Command) validate() []cartridge.Error {
	var errs []cartridge.Error
	add := func(at string, format string, args ...any) {
		errs = append(errs, cartridge.Error{Path: at, Message: fmt.Sprintf(format, args...)})
	}
	name := func(at string, value string) {
		if utf8.RuneCountInString(value) > MaxName || !namePattern.MatchString(value) {
			add(at, "must be 1 to %d characters: words of letters, digits and _.:+- separated by single blanks", MaxName)
		}
	}
	name("/name", c.Name)
	if c.Args != nil {
		if err := checkI18n(*c.Args, MaxArgs); err != "" {
			add("/args", "%s", err)
		}
	}
	if c.Description == (cartridge.I18n{}) {
		add("/description", "required")
	} else if err := checkI18n(c.Description, MaxDescription); err != "" {
		add("/description", "%s", err)
	}
	if len(c.Aliases) > MaxAliases {
		add("/aliases", "at most %d aliases", MaxAliases)
	}
	for i, alias := range c.Aliases {
		name(fmt.Sprintf("/aliases/%d", i), alias)
	}
	if c.Category != "" && !slices.Contains(Categories, c.Category) {
		add("/category", "must be one of %s", strings.Join(Categories, ", "))
	}
	return errs
}

// checkI18n checks a localized text (cartridge.I18n, SPEC §4.1) like the texts of config schemas: de and en are both
// required, and each is a text of one line (checkText). It returns the problem or "".
func checkI18n(value cartridge.I18n, max int) string {
	if strings.TrimSpace(value.De) == "" || strings.TrimSpace(value.En) == "" {
		return "needs de and en"
	}
	for _, text := range []string{value.De, value.En} {
		if err := checkText(text, max); err != "" {
			return err
		}
	}
	return ""
}

// checkText checks a text of one line: not blank, no blanks at the ends, no control characters, at most max
// characters. It returns the problem or "".
func checkText(value string, max int) string {
	if !utf8.ValidString(value) || strings.TrimSpace(value) == "" || strings.TrimSpace(value) != value ||
		strings.ContainsFunc(value, unicode.IsControl) || utf8.RuneCountInString(value) > max {
		return fmt.Sprintf("must be 1 to %d characters on one line, without blanks at the ends", max)
	}
	return ""
}

// names returns the name and the aliases of a command.
func (c Command) names() []string {
	return append([]string{c.Name}, c.Aliases...)
}

// key compares names without regard to letter case: Source engine consoles ignore it.
func key(name string) string {
	return strings.ToLower(name)
}

// Resolve merges the commands of a game with the shared catalogs it includes. The commands of the game come first,
// then those of every catalog in the order of include. A command of the game replaces every included command that
// shares a name or an alias with it: the name or any alias of the one equals the name or any alias of the other.
// Every name and alias is unique in the result (without regard to letter case), which has at most MaxCommands
// commands. catalogs maps the name of every shared catalog to its parsed list; a catalog includes nothing.
func Resolve(game *List, catalogs map[string]*List) ([]Command, error) {
	var errs []cartridge.Error
	add := func(at string, format string, args ...any) {
		errs = append(errs, cartridge.Error{Path: at, Message: fmt.Sprintf(format, args...)})
	}
	// The names and aliases of the game. An included command with one of them is replaced.
	own := map[string]bool{}
	for _, command := range game.Commands {
		for _, name := range command.names() {
			own[key(name)] = true
		}
	}
	// Which included command every name and alias of the result belongs to, for the error of a duplicate.
	origin := map[string]string{}
	resolved := slices.Clone(game.Commands)
	for i, name := range game.Include {
		at := fmt.Sprintf("/include/%d", i)
		catalog, ok := catalogs[name]
		if !ok {
			add(at, "unknown catalog %s", name)
			continue
		}
		if len(catalog.Include) > 0 {
			add(at, "catalog %s must not include other catalogs", name)
			continue
		}
		for _, command := range catalog.Commands {
			if slices.ContainsFunc(command.names(), func(alias string) bool { return own[key(alias)] }) {
				continue
			}
			for _, alias := range command.names() {
				if other, taken := origin[key(alias)]; taken {
					add(at, "%s of %s in catalog %s is already a name or an alias of %s; a command of the game named %s replaces both",
						alias, command.Name, name, other, alias)
				}
			}
			for _, alias := range command.names() {
				if _, taken := origin[key(alias)]; !taken {
					origin[key(alias)] = command.Name + " in catalog " + name
				}
			}
			resolved = append(resolved, command)
		}
	}
	if len(resolved) > MaxCommands {
		add("/commands", "%d commands with the includes, at most %d", len(resolved), MaxCommands)
	}
	if len(errs) > 0 {
		return nil, &cartridge.ValidationError{Errors: errs}
	}
	return resolved, nil
}

// Marshal returns the resolved document of the platform (Document) as indented JSON with a final newline. HTML
// characters stay as they are: arguments are written as <player>.
func Marshal(commands []Command) []byte {
	if commands == nil {
		commands = []Command{}
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	// Encoding plain strings and slices cannot fail.
	_ = encoder.Encode(Document{APIVersion: APIVersion, ConsoleCommands: commands})
	return buffer.Bytes()
}

//go:embed console-commands.v1.json
var schemaJSON []byte

// SchemaURL is the $id of the JSON schema of the resolved document.
const SchemaURL = "https://github.com/IPS-Hosting/game-images/cartridge/internal/consolecommands/console-commands.v1.json"

// SchemaJSON returns the JSON schema of the resolved document (games/<short>/console-commands.json).
func SchemaJSON() []byte {
	return bytes.Clone(schemaJSON)
}

var compileSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, fmt.Errorf("embedded schema is invalid JSON: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(SchemaURL, document); err != nil {
		return nil, fmt.Errorf("embedded schema: %w", err)
	}
	return compiler.Compile(SchemaURL)
})

var printer = message.NewPrinter(language.English)

// ValidateJSON validates a resolved document against its JSON schema, which the platform uses as well. It returns a
// *cartridge.ValidationError with the violations.
func ValidateJSON(data []byte) error {
	compiled, err := compileSchema()
	if err != nil {
		return err
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return invalid("", "invalid JSON: %v", err)
	}
	err = compiled.Validate(instance)
	var validationErr *jsonschema.ValidationError
	if err == nil || !errors.As(err, &validationErr) {
		return err
	}
	var errs []cartridge.Error
	collectLeaves(validationErr, &errs)
	return &cartridge.ValidationError{Errors: errs}
}

// collectLeaves flattens the validation error tree to its most specific causes.
func collectLeaves(err *jsonschema.ValidationError, out *[]cartridge.Error) {
	if len(err.Causes) == 0 {
		*out = append(*out, cartridge.Error{Path: "/" + strings.Join(err.InstanceLocation, "/"), Message: err.ErrorKind.LocalizedString(printer)})
		return
	}
	for _, cause := range err.Causes {
		collectLeaves(cause, out)
	}
}
