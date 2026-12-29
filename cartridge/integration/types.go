// Package integration implements game integrations (SPEC §14.4): what the panel shows of a running game and what it
// can do in it, such as players, access lists, facts, metrics, worlds and actions. A game declares it in
// games/<short>/integration.yaml, so that a new game needs no code in ipsd, the API or the panel.
//
// The package parses and checks the file (Parse, Check), reads the declared values from a running server and runs the
// declared actions (Engine). ipsd and the test tool of the catalog use the same engine with their own Host.
//
// An integration is for the panel only: it is not part of the game image, and the runner in the container ignores it.
package integration

import (
	"encoding/json"
	"errors"

	"github.com/ips-hosting/game-images/cartridge"
)

// APIVersion is the version of the format.
const APIVersion = 1

// Integration is the document games/<short>/integration.yaml. The platform reads the generated integration.json,
// which has the same fields with every text in both languages.
type Integration struct {
	APIVersion int `json:"apiVersion"`
	// Names renames blocks of the panel in the words of the game, e.g. worlds: Prospects.
	Names map[string]Text `json:"names,omitempty"`
	// Overview lists the facts and metrics on the overview page of the server, in this order: facts.<id>, metrics.<id>.
	Overview []string `json:"overview,omitempty"`

	// Sources are the connections to the game other than its console and its files.
	Sources map[string]Source `json:"sources,omitempty"`
	// Reads are named documents that are read from the game. The blocks take their values from them.
	Reads map[string]Read `json:"reads,omitempty"`

	// Players are the connected players.
	Players *Table `json:"players,omitempty"`
	// Lists are access lists: admins, whitelist, bans.
	Lists []Table `json:"lists,omitempty"`
	// Worlds are the saves of the game.
	Worlds *Table `json:"worlds,omitempty"`
	// Backups are copies of the world that the game itself made. The panel shows them next to its own backups of the
	// whole server, so they are never among the worlds.
	Backups *Table `json:"backups,omitempty"`
	// Tables are further tables of the game, e.g. guilds.
	Tables []Table `json:"tables,omitempty"`

	Facts     []Fact     `json:"facts,omitempty"`
	Metrics   []Metric   `json:"metrics,omitempty"`
	Actions   []Action   `json:"actions,omitempty"`
	Web       []Web      `json:"web,omitempty"`
	Map       *Map       `json:"map,omitempty"`
	Join      []Join     `json:"join,omitempty"`
	Setup     []Setup    `json:"setup,omitempty"`
	Events    []Event    `json:"events,omitempty"`
	Artifacts []Artifact `json:"artifacts,omitempty"`

	// Commands are the console commands that the running server knows, e.g. those of its addons.
	Commands *Commands `json:"commands,omitempty"`
}

// Commands lists the console commands of a running server. The panel suggests them while the customer types, next to
// those of console-commands.yaml, which win. Nothing runs them by itself.
type Commands struct {
	// From is a list of objects with name and, optionally, args and help, or a list of names.
	From Strings `json:"from"`
}

// Text is a text in German and English. A plain string is the same in both languages.
type Text struct {
	De string `json:"de"`
	En string `json:"en"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (t *Text) UnmarshalJSON(data []byte) error {
	var plain string
	if json.Unmarshal(data, &plain) == nil {
		t.De, t.En = plain, plain
		return nil
	}
	var both struct {
		De *string `json:"de"`
		En *string `json:"en"`
	}
	if err := unmarshalStrict(data, &both); err != nil {
		return err
	}
	if both.De == nil || both.En == nil {
		return errors.New("a localized text needs de and en")
	}
	t.De, t.En = *both.De, *both.En
	return nil
}

// Strings is one string or a list of strings.
type Strings []string

// UnmarshalJSON implements json.Unmarshaler.
func (s *Strings) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*s = Strings{one}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		return errors.New("must be a string or a list of strings")
	}
	*s = list
	return nil
}

// Kinds of a Source.
const (
	SourceHTTP = "http"
	SourceRcon = "rcon"
)

// Dialects of an RCON source.
const (
	DialectSource   = "source"
	DialectBattlEye = "battleye"
)

// Source is a connection to the game. It is opened to the address of the container, so a port needs no exposure.
type Source struct {
	Kind string `json:"kind"`
	// Port is a port of the definition; ContainerPort a fixed port that the definition does not list, which is
	// therefore not reachable from outside. Exactly one is set.
	Port          string `json:"port,omitempty"`
	ContainerPort int    `json:"containerPort,omitempty"`

	// Scheme is http (default) or https; Insecure accepts a self-signed certificate.
	Scheme   string `json:"scheme,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
	BasePath string `json:"basePath,omitempty"`
	// Headers are sent with every request. Their values may use {{ setting.<key> }} and {{ token }}.
	Headers map[string]string `json:"headers,omitempty"`
	// User and PasswordSetting log in with HTTP basic auth.
	User string `json:"user,omitempty"`
	// Login gets a token before the first request; {{ token }} is its value.
	Login *Login `json:"login,omitempty"`
	// Signing signs the requests: vrage is the scheme of the Space Engineers remote API with PasswordSetting as key.
	Signing string `json:"signing,omitempty"`

	// Dialect of an RCON source: source (default) or battleye.
	Dialect         string `json:"dialect,omitempty"`
	PasswordSetting string `json:"passwordSetting,omitempty"`

	// When is the condition on the settings under which the source exists, e.g. a password is set. Unavailable says
	// what the customer has to do otherwise.
	When        *cartridge.Condition `json:"when,omitempty"`
	Unavailable *Text                `json:"unavailable,omitempty"`
}

// Login is the request that returns the token of a source.
type Login struct {
	Method string `json:"method,omitempty"`
	Path   string `json:"path"`
	Body   any    `json:"body,omitempty"`
	// Token is the dot path of the token in the JSON response.
	Token string `json:"token"`
}

// Read is one document read from the game. Exactly one of HTTP, Console, Rcon, File, Dir and Log is set.
type Read struct {
	HTTP    *HTTPRead    `json:"http,omitempty"`
	Console *ConsoleRead `json:"console,omitempty"`
	Rcon    *RconRead    `json:"rcon,omitempty"`
	File    *FileRead    `json:"file,omitempty"`
	Dir     *DirRead     `json:"dir,omitempty"`
	Log     *LogRead     `json:"log,omitempty"`
	Parse   *Parser      `json:"parse,omitempty"`
	// Every is how often the document is read while somebody looks at it, in seconds (default 15).
	Every int `json:"every,omitempty"`
	// OnDemand reads are never read for the metrics, only while somebody looks at the server.
	OnDemand bool                 `json:"onDemand,omitempty"`
	When     *cartridge.Condition `json:"when,omitempty"`
}

// HTTPRead is a request to an HTTP source.
type HTTPRead struct {
	Source string `json:"source"`
	Method string `json:"method,omitempty"`
	Path   string `json:"path"`
	Body   any    `json:"body,omitempty"`
}

// ConsoleRead sends a command to the console and collects the lines of its answer.
type ConsoleRead struct {
	Command string `json:"command"`
	// Output matches the lines of the answer. They are not shown in the console of the customer; other lines are.
	Output string `json:"output"`
	// End matches the last line of the answer. Without it, the answer ends when no line came for a moment.
	End string `json:"end,omitempty"`
}

// RconRead runs a command over an RCON source.
type RconRead struct {
	Source  string `json:"source"`
	Command string `json:"command"`
}

// FileRead reads a file of the server, relative to the data directory. A pattern reads the newest match.
type FileRead struct {
	Path string `json:"path"`
	// MaxAge ignores a file that was not written for so many seconds, e.g. the status file of a stopped helper.
	MaxAge int `json:"maxAge,omitempty"`
}

// DirRead lists files or directories. The document is {entries: [{name, path, size, modified}]}, newest first.
type DirRead struct {
	Path string `json:"path"`
	// Type is file or dir; empty lists both.
	Type string `json:"type,omitempty"`
	// Name takes the name of an entry from the first group of this pattern on its file name, or on its whole path when
	// the pattern has a slash (worlds that are directories: path */level.dat, name ^(.+)/level\.dat$). Named
	// groups are further fields of the entry. Others are left out.
	Name string `json:"name,omitempty"`
	// Exclude leaves out the entries whose file name (or path, like Name) matches, e.g. the backups among the worlds.
	Exclude string `json:"exclude,omitempty"`
}

// LogRead keeps the last console line since the start of the server that matches Pattern. The document has its groups.
type LogRead struct {
	Pattern string `json:"pattern"`
	// Clear drops the value when a line matches, e.g. when a code was revoked.
	Clear string `json:"clear,omitempty"`
}

// Formats of a Parser besides the adapters in adapters.go.
const (
	FormatJSON  = "json"
	FormatLines = "lines"
	FormatRegex = "regex"
	FormatINI   = "ini"
	FormatText  = "text"
)

// Parser turns the answer of a read into a document.
type Parser struct {
	// Format is json (default of http), lines (list), regex, ini, text or an adapter (Adapters).
	Format string `json:"format"`
	// Pattern of regex: its named groups are the fields of the document. With Each, every match is an entry of list.
	Pattern string `json:"pattern,omitempty"`
	Each    bool   `json:"each,omitempty"`
	// Comment starts a line that lines skips, e.g. //. Section and Prefix: see ListFile.
	Comment string `json:"comment,omitempty"`
	Section string `json:"section,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
}

// Types of a value, which decide how the panel shows it.
var ValueTypes = []string{"text", "number", "percent", "duration", "bytes", "date", "countdown", "boolean"}

// Icons are the names for the field icon. They say what is meant; the panel chooses the picture.
var Icons = []string{
	"player", "players", "kick", "ban", "unban", "message", "announce", "owner", "key", "shield", "allow", "remove", "add", "edit",
	"map", "world", "save", "load", "restart", "stop", "play", "undo", "delete", "copy", "download", "file", "video", "bug",
	"clock", "calendar", "day", "night", "weather", "skull", "heart", "danger", "speed", "memory", "cpu", "network",
	"box", "animal", "plant", "law", "money", "meteor", "science", "building", "vehicle", "machine", "guild", "gift", "teleport",
	"link", "globe", "lock", "unlock", "plugin", "game", "star", "flag", "bolt", "list", "info", "version",
}

// Value takes a value out of the reads.
type Value struct {
	// From is <read>.<dot path>, or several of which the first with a value is taken.
	From Strings `json:"from"`
	// Scale multiplies a number.
	Scale *float64 `json:"scale,omitempty"`
	// Count is the number of entries of a list.
	Count bool `json:"count,omitempty"`
}

// Fact is a single value of the game.
type Fact struct {
	ID          string `json:"id"`
	Name        Text   `json:"name"`
	Description *Text  `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Type        string `json:"type,omitempty"`
	Unit        *Text  `json:"unit,omitempty"`
	Value
	// Texts replaces values, e.g. the names of phases.
	Texts map[string]Text      `json:"texts,omitempty"`
	When  *cartridge.Condition `json:"when,omitempty"`
}

// MaxMetrics limits the metrics of a game: each is a time series per server.
const MaxMetrics = 8

// Metric is a number whose course the panel shows.
type Metric struct {
	ID          string `json:"id"`
	Name        Text   `json:"name"`
	Description *Text  `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Unit        string `json:"unit,omitempty"`
	Value
	// Worse says which direction is bad: lower or higher. The course keeps the worst value of an interval.
	Worse string `json:"worse,omitempty"`
	// Good is the value of a healthy server, e.g. the target tick rate.
	Good *float64             `json:"good,omitempty"`
	When *cartridge.Condition `json:"when,omitempty"`
}

// Table is a list of rows: players, an access list, worlds or a table of the game.
type Table struct {
	ID          string `json:"id,omitempty"`
	Name        *Text  `json:"name,omitempty"`
	Description *Text  `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	// From is the list of the rows (see Value.From).
	From Strings `json:"from,omitempty"`
	// Fields are the dot paths of the id and the name of a row. A list of plain strings needs none.
	Fields *RowFields `json:"fields,omitempty"`
	// File is a text file with one entry per line. The generated file has a read, From and the actions add and remove
	// instead.
	File    *ListFile `json:"file,omitempty"`
	Columns []Column  `json:"columns,omitempty"`
	// Active marks the row in use: the row whose id is the value of the setting.
	Active *ActiveRow `json:"active,omitempty"`
	// Add is the action of the button that adds a row.
	Add *Action `json:"add,omitempty"`
	// Actions are the actions of a row. They may use {{ row.id }}, {{ row.name }} and {{ row.<column> }}.
	Actions []Action `json:"actions,omitempty"`
	// Empty is shown when the table has no rows; NotEmpty is a hint while it has rows.
	Empty    *Text                `json:"empty,omitempty"`
	NotEmpty *Text                `json:"notEmpty,omitempty"`
	When     *cartridge.Condition `json:"when,omitempty"`
	// Unavailable says what the customer has to do when When is false.
	Unavailable *Text `json:"unavailable,omitempty"`
}

// RowFields are the dot paths of a row. Without an id, the name identifies the row.
type RowFields struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// ListFile is an access list in a text file with one entry per line.
type ListFile struct {
	Path string `json:"path"`
	// Entry describes the entry that is added.
	Entry Input `json:"entry"`
	// Comment starts a comment, e.g. // or #; it ends the entry of a line.
	Comment string `json:"comment,omitempty"`
	// Section is the section of an INI file that has the entries, Prefix the text before every entry, e.g. "Admin=".
	Section string `json:"section,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
	// Reload is a console command that makes a running server read the file again.
	Reload string `json:"reload,omitempty"`
	// Permission is the permission to add and remove entries, see Action.Permission: console for a list of admins.
	Permission string `json:"permission,omitempty"`
}

// ActiveRow is the setting that holds the id of the row in use. Select lets the customer choose another row; the
// generated file has the action select instead.
type ActiveRow struct {
	Setting string `json:"setting"`
	Select  bool   `json:"select,omitempty"`
}

// Column is a further value of a row.
type Column struct {
	ID   string `json:"id"`
	Name Text   `json:"name"`
	Path string `json:"path"`
	Type string `json:"type,omitempty"`
	Unit *Text  `json:"unit,omitempty"`
	// Scale multiplies a number.
	Scale *float64        `json:"scale,omitempty"`
	Texts map[string]Text `json:"texts,omitempty"`
	// Sensitive columns are only sent to users who may moderate, e.g. the position of a player.
	Sensitive bool `json:"sensitive,omitempty"`
}

// Permissions of an action.
const (
	PermissionModerate = "moderate"
	PermissionWorld    = "world"
	PermissionConsole  = "console"
)

// Values of Action.Backup.
const (
	BackupOptional = "optional"
	BackupNone     = "none"
)

// Action is something the customer can do in the game.
type Action struct {
	ID          string `json:"id,omitempty"`
	Name        Text   `json:"name"`
	Description *Text  `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	// Confirm is the question before the action runs.
	Confirm *Text   `json:"confirm,omitempty"`
	Inputs  []Input `json:"inputs,omitempty"`
	// Permission is moderate (default), world or console. An action with world changes or deletes the world. An action with console gives or takes a rank in the game (admin, operator,
	// moderator, …): it needs the right to send console commands, because a rank can allow as much.
	Permission string `json:"permission,omitempty"`
	// Offline actions run while the server is stopped: a running server is stopped before and started again.
	Offline bool `json:"offline,omitempty"`
	// Backup says whether the platform backs up the server before an action that is offline, deletes or copies files. It
	// stops a running server for it. Without a value it does unless the customer switches it off. BackupOptional: only when the
	// customer wants it. BackupNone: never, for an action that cannot lose anything of the world.
	Backup string `json:"backup,omitempty"`
	// Settings are written before the steps. Restart restarts a running server afterwards.
	Settings map[string]string `json:"settings,omitempty"`
	Restart  bool              `json:"restart,omitempty"`
	Run      []Step            `json:"run,omitempty"`
	// Live is set in the generated file for an action that needs a running server.
	Live bool `json:"live,omitempty"`

	When        *cartridge.Condition `json:"when,omitempty"`
	Unavailable *Text                `json:"unavailable,omitempty"`
}

// InputTypes are the types of an input.
var InputTypes = []string{"text", "number", "boolean", "select"}

// Input is a value that the customer enters for an action.
type Input struct {
	ID          string        `json:"id,omitempty"`
	Name        Text          `json:"name"`
	Description *Text         `json:"description,omitempty"`
	Type        string        `json:"type,omitempty"`
	Placeholder string        `json:"placeholder,omitempty"`
	Default     *string       `json:"default,omitempty"`
	Optional    bool          `json:"optional,omitempty"`
	Pattern     string        `json:"pattern,omitempty"`
	MaxLength   int           `json:"maxLength,omitempty"`
	Min         *float64      `json:"min,omitempty"`
	Max         *float64      `json:"max,omitempty"`
	Options     []InputOption `json:"options,omitempty"`
}

// InputOption is one choice of a select.
type InputOption struct {
	Value string `json:"value"`
	Name  Text   `json:"name"`
}

// Step is one step of an action. Exactly one field is set.
type Step struct {
	// Console sends a command to the console of the game. With OnlyRunning, it is skipped while the server is stopped.
	Console     string `json:"console,omitempty"`
	OnlyRunning bool   `json:"onlyRunning,omitempty"`
	// ConsoleCheck sends a command and reads the answer.
	ConsoleCheck *ConsoleCheck `json:"consoleCheck,omitempty"`
	HTTP         *HTTPRead     `json:"http,omitempty"`
	Rcon         *RconRead     `json:"rcon,omitempty"`
	// ListFile changes a text file with one entry per line.
	ListFile *ListFileStep `json:"listFile,omitempty"`
	// JSONList changes a list in a JSON file.
	JSONList *JSONListStep `json:"jsonList,omitempty"`
	// Delete removes files and directories, Copy copies a file or a directory and replaces the target, unless it is new.
	Delete Strings   `json:"delete,omitempty"`
	Copy   *CopyStep `json:"copy,omitempty"`
	// Wait waits so many seconds.
	Wait int `json:"wait,omitempty"`
}

// ConsoleCheck is a console command with an expected answer.
type ConsoleCheck struct {
	Command string `json:"command"`
	// Success and Failure match the line that tells how the command ended. The failure line is shown to the customer,
	// or only its group message.
	Success string `json:"success,omitempty"`
	Failure string `json:"failure,omitempty"`
}

// ListFileStep adds or removes an entry.
type ListFileStep struct {
	Path    string `json:"path"`
	Comment string `json:"comment,omitempty"`
	Section string `json:"section,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
	Add     string `json:"add,omitempty"`
	Remove  string `json:"remove,omitempty"`
}

// JSONListStep adds or removes an entry of the list at the dot path At (empty: the document is the list). Remove
// compares the entry, or its field Key.
type JSONListStep struct {
	Path   string `json:"path"`
	At     string `json:"at,omitempty"`
	Add    any    `json:"add,omitempty"`
	Remove string `json:"remove,omitempty"`
	Key    string `json:"key,omitempty"`
}

// CopyStep copies From to To. An existing target is replaced.
type CopyStep struct {
	From string `json:"from"`
	To   string `json:"to"`
	// New refuses the action when the target exists.
	New bool `json:"new,omitempty"`
}

// Web is a web interface of the game on one of its ports.
type Web struct {
	ID          string               `json:"id"`
	Name        Text                 `json:"name"`
	Description *Text                `json:"description,omitempty"`
	Icon        string               `json:"icon,omitempty"`
	Port        string               `json:"port"`
	Path        string               `json:"path,omitempty"`
	When        *cartridge.Condition `json:"when,omitempty"`
	Unavailable *Text                `json:"unavailable,omitempty"`
}

// Map draws rows with a position. Players need the columns X and Y.
type Map struct {
	Table string `json:"table"`
	X     string `json:"x"`
	Y     string `json:"y"`
	// Bounds are [minX, minY, maxX, maxY] in the coordinates of the game. FlipY is set when Y grows downwards.
	Bounds []float64 `json:"bounds"`
	FlipY  bool      `json:"flipY,omitempty"`
}

// JoinTypes say how the panel shows a way to join.
var JoinTypes = []string{"address", "code", "link", "text"}

// Join is a way for players to get on the server.
type Join struct {
	ID          string `json:"id"`
	Name        Text   `json:"name"`
	Description *Text  `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Type        string `json:"type"`
	// Text may use {{ server.ip }}, {{ port.<identifier> }}, {{ setting.<key> }} and {{ value }}, the value of From.
	Text string               `json:"text,omitempty"`
	From Strings              `json:"from,omitempty"`
	When *cartridge.Condition `json:"when,omitempty"`
}

// Setup is a step until the server is ready for players.
type Setup struct {
	ID          string `json:"id"`
	Name        Text   `json:"name"`
	Description Text   `json:"description"`
	// Done is the condition on the settings, DoneFrom the value of the game that says that the step is done. OpenFrom
	// is a value that the game has only while the step is open. False, 0 and empty are no value.
	Done     *cartridge.Condition `json:"done,omitempty"`
	DoneFrom Strings              `json:"doneFrom,omitempty"`
	OpenFrom Strings              `json:"openFrom,omitempty"`
	Optional bool                 `json:"optional,omitempty"`
	// Link is a page the customer needs, Setting the setting to fill in, Action the action that does it, Code a
	// value of the game to enter on the page.
	Link    string               `json:"link,omitempty"`
	Setting string               `json:"setting,omitempty"`
	Action  *Action              `json:"action,omitempty"`
	Code    Strings              `json:"code,omitempty"`
	When    *cartridge.Condition `json:"when,omitempty"`
}

// EventKinds are the kinds of events, which decide the icon and the filter of the panel.
var EventKinds = []string{"join", "leave", "chat", "kill", "death", "world", "warning", "info"}

// Event is a kind of line in the log that the panel shows as an event.
type Event struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// File is a log file of the game, the newest match of a pattern; empty is the console.
	File    string `json:"file,omitempty"`
	Pattern string `json:"pattern"`
	// Text may use {{ <group> }} for the named groups of the pattern.
	Text Text `json:"text"`
}

// Artifact are files of the server with a meaning, e.g. demos or crash reports.
type Artifact struct {
	ID          string  `json:"id"`
	Name        Text    `json:"name"`
	Description *Text   `json:"description,omitempty"`
	Icon        string  `json:"icon,omitempty"`
	Path        Strings `json:"path"`
	// Backup marks copies of the world that the game made and that can only be downloaded. The panel shows them with
	// the backups.
	Backup bool `json:"backup,omitempty"`
}
