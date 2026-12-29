package integration

import (
	"fmt"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ips-hosting/game-images/cartridge"
)

// Limits of an integration.
const (
	MaxSources   = 4
	MaxReads     = 32
	MaxItems     = 24 // facts, actions, lists, tables, events, … per block
	MaxColumns   = 12
	MaxInputs    = 8
	MaxSteps     = 12
	MinEvery     = 5
	maxText      = 400
	maxPattern   = 2000
	maxTemplates = 4096
)

var (
	idPattern   = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,31}$`)
	iconPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	pathPattern = regexp.MustCompile(`^[A-Za-z0-9_$-]+((\.|\\.)[A-Za-z0-9_$ -]+)*$`)
)

// Blocks are the names of the blocks that Integration.Names may rename.
var Blocks = []string{"players", "lists", "worlds", "backups", "tables", "facts", "metrics", "actions", "web", "map", "join", "setup", "events", "artifacts"}

type checker struct {
	i    *Integration
	d    *cartridge.Definition // nil in validate
	errs []cartridge.Error
}

func (c *checker) add(at string, format string, args ...any) {
	c.errs = append(c.errs, cartridge.Error{Path: at, Message: fmt.Sprintf(format, args...)})
}

// validate checks everything that needs no definition.
func (i *Integration) validate() []cartridge.Error {
	c := &checker{i: i}
	if i.APIVersion != APIVersion {
		c.add("/apiVersion", "must be %d", APIVersion)
	}
	c.walk()
	return c.errs
}

// Check checks an integration against the definition of its game: the settings, ports and conditions it refers to.
func Check(i *Integration, d *cartridge.Definition) []cartridge.Error {
	c := &checker{i: i, d: d}
	c.walk()
	return c.errs
}

func (c *checker) walk() {
	i := c.i
	for name, text := range i.Names {
		if !slices.Contains(Blocks, name) {
			c.add("/names/"+name, "unknown block, must be one of %s", strings.Join(Blocks, ", "))
		}
		c.text("/names/"+name, text, 40)
	}
	if len(i.Sources) > MaxSources {
		c.add("/sources", "at most %d", MaxSources)
	}
	for _, id := range slices.Sorted(maps.Keys(i.Sources)) {
		c.source("/sources/"+id, id, i.Sources[id])
	}
	if len(i.Reads) > MaxReads {
		c.add("/reads", "at most %d", MaxReads)
	}
	for _, id := range slices.Sorted(maps.Keys(i.Reads)) {
		c.read("/reads/"+id, id, i.Reads[id])
	}
	if i.Players != nil {
		c.table("/players", *i.Players, false)
	}
	if i.Worlds != nil {
		c.table("/worlds", *i.Worlds, false)
	}
	if i.Backups != nil {
		c.table("/backups", *i.Backups, false)
		if i.Backups.Add != nil {
			c.add("/backups/add", "not allowed: the game makes its backups itself")
		}
	}
	c.items("/lists", len(i.Lists))
	seen := map[string]bool{}
	for n, table := range i.Lists {
		c.unique(seen, fmt.Sprintf("/lists/%d", n), table.ID)
		c.table(fmt.Sprintf("/lists/%d", n), table, true)
	}
	c.items("/tables", len(i.Tables))
	seen = map[string]bool{}
	for n, table := range i.Tables {
		c.unique(seen, fmt.Sprintf("/tables/%d", n), table.ID)
		c.table(fmt.Sprintf("/tables/%d", n), table, true)
	}
	c.items("/facts", len(i.Facts))
	seen = map[string]bool{}
	for n, fact := range i.Facts {
		at := fmt.Sprintf("/facts/%d", n)
		c.unique(seen, at, fact.ID)
		c.head(at, fact.Name, fact.Description, fact.Icon)
		c.valueType(at+"/type", fact.Type)
		c.value(at, fact.Value)
		c.condition(at+"/when", fact.When)
	}
	if len(i.Metrics) > MaxMetrics {
		c.add("/metrics", "at most %d", MaxMetrics)
	}
	seen = map[string]bool{}
	for n, metric := range i.Metrics {
		at := fmt.Sprintf("/metrics/%d", n)
		c.unique(seen, at, metric.ID)
		c.head(at, metric.Name, metric.Description, metric.Icon)
		if utf8.RuneCountInString(metric.Unit) > 16 {
			c.add(at+"/unit", "at most 16 characters")
		}
		c.value(at, metric.Value)
		if !slices.Contains([]string{"", "lower", "higher"}, metric.Worse) {
			c.add(at+"/worse", "must be lower or higher")
		}
		c.condition(at+"/when", metric.When)
	}
	c.items("/actions", len(i.Actions))
	seen = map[string]bool{}
	for n, action := range i.Actions {
		at := fmt.Sprintf("/actions/%d", n)
		c.unique(seen, at, action.ID)
		c.action(at, action, nil)
	}
	c.items("/web", len(i.Web))
	seen = map[string]bool{}
	for n, web := range i.Web {
		at := fmt.Sprintf("/web/%d", n)
		c.unique(seen, at, web.ID)
		c.head(at, web.Name, web.Description, web.Icon)
		if web.Path != "" && !strings.HasPrefix(web.Path, "/") {
			c.add(at+"/path", "must start with /")
		}
		if c.d != nil {
			port := findPort(c.d, web.Port)
			switch {
			case port == nil:
				c.add(at+"/port", "the definition has no port %q", web.Port)
			case port.AppProtocol == nil || *port.AppProtocol != cartridge.PortAppHTTP:
				c.add(at+"/port", "the port %s needs appProtocol: http in the definition", web.Port)
			}
		}
		c.available(at, web.When, web.Unavailable)
	}
	c.gameMap()
	c.items("/join", len(i.Join))
	seen = map[string]bool{}
	for n, join := range i.Join {
		at := fmt.Sprintf("/join/%d", n)
		c.unique(seen, at, join.ID)
		c.head(at, join.Name, join.Description, join.Icon)
		if !slices.Contains(JoinTypes, join.Type) {
			c.add(at+"/type", "must be one of %s", strings.Join(JoinTypes, ", "))
		}
		if join.Text == "" && len(join.From) == 0 {
			c.add(at, "needs text or from")
		}
		c.refs(at+"/from", join.From)
		c.template(at+"/text", join.Text, func(name string) bool {
			return name == "server.ip" || name == "value" && len(join.From) > 0 || strings.HasPrefix(name, "port.") || strings.HasPrefix(name, "setting.")
		})
		c.condition(at+"/when", join.When)
	}
	c.items("/setup", len(i.Setup))
	seen = map[string]bool{}
	for n, setup := range i.Setup {
		at := fmt.Sprintf("/setup/%d", n)
		c.unique(seen, at, setup.ID)
		c.text(at+"/name", setup.Name, 80)
		c.text(at+"/description", setup.Description, 800)
		if setup.Done == nil && len(setup.DoneFrom) == 0 && len(setup.OpenFrom) == 0 {
			c.add(at, "needs done or doneFrom")
		}
		c.condition(at+"/done", setup.Done)
		c.refs(at+"/doneFrom", setup.DoneFrom)
		c.refs(at+"/openFrom", setup.OpenFrom)
		c.refs(at+"/code", setup.Code)
		c.condition(at+"/when", setup.When)
		c.setting(at+"/setting", setup.Setting)
		if setup.Link != "" {
			if u, err := url.Parse(setup.Link); err != nil || u.Scheme != "https" || u.Host == "" {
				c.add(at+"/link", "must be an https URL")
			}
		}
		if setup.Action != nil {
			c.action(at+"/action", *setup.Action, nil)
		}
	}
	c.items("/events", len(i.Events))
	seen = map[string]bool{}
	for n, event := range i.Events {
		at := fmt.Sprintf("/events/%d", n)
		c.unique(seen, at, event.ID)
		if !slices.Contains(EventKinds, event.Kind) {
			c.add(at+"/kind", "must be one of %s", strings.Join(EventKinds, ", "))
		}
		if event.File != "" {
			c.dataPath(at+"/file", event.File)
		}
		groups := c.pattern(at+"/pattern", event.Pattern, true)
		c.text(at+"/text", event.Text, maxText)
		for _, text := range []string{event.Text.De, event.Text.En} {
			c.template(at+"/text", text, func(name string) bool { return slices.Contains(groups, name) })
		}
	}
	c.items("/artifacts", len(i.Artifacts))
	seen = map[string]bool{}
	for n, artifact := range i.Artifacts {
		at := fmt.Sprintf("/artifacts/%d", n)
		c.unique(seen, at, artifact.ID)
		c.head(at, artifact.Name, artifact.Description, artifact.Icon)
		if len(artifact.Path) == 0 || len(artifact.Path) > 8 {
			c.add(at+"/path", "must have 1 to 8 paths")
		}
		for _, p := range artifact.Path {
			c.dataPath(at+"/path", p)
		}
	}
	if i.Commands != nil {
		if len(i.Commands.From) == 0 {
			c.add("/commands/from", "is required")
		}
		c.refs("/commands/from", i.Commands.From)
	}
	if len(i.Overview) > 8 {
		c.add("/overview", "at most 8")
	}
	for n, ref := range i.Overview {
		block, id, _ := strings.Cut(ref, ".")
		found := block == "facts" && slices.ContainsFunc(i.Facts, func(f Fact) bool { return f.ID == id }) ||
			block == "metrics" && slices.ContainsFunc(i.Metrics, func(m Metric) bool { return m.ID == id })
		if !found {
			c.add(fmt.Sprintf("/overview/%d", n), "%q is no facts.<id> or metrics.<id> of this integration", ref)
		}
	}
}

func (c *checker) items(at string, n int) {
	if n > MaxItems {
		c.add(at, "at most %d", MaxItems)
	}
}

func (c *checker) unique(seen map[string]bool, at string, id string) {
	if !idPattern.MatchString(id) {
		c.add(at+"/id", "must match %s", idPattern)
	} else if seen[id] {
		c.add(at+"/id", "%q is used twice", id)
	}
	seen[id] = true
}

func (c *checker) text(at string, text Text, limit int) {
	for lang, value := range map[string]string{"de": text.De, "en": text.En} {
		if strings.TrimSpace(value) == "" || strings.TrimSpace(value) != value {
			c.add(at+"/"+lang, "must not be empty or have blanks at the ends")
		}
		if utf8.RuneCountInString(value) > limit {
			c.add(at+"/"+lang, "at most %d characters", limit)
		}
	}
}

func (c *checker) optionalText(at string, text *Text) {
	if text != nil {
		c.text(at, *text, maxText)
	}
}

func (c *checker) head(at string, name Text, description *Text, icon string) {
	c.text(at+"/name", name, 60)
	c.optionalText(at+"/description", description)
	if icon != "" && !iconPattern.MatchString(icon) {
		c.add(at+"/icon", "must be the name of a Lucide icon")
	}
}

func (c *checker) valueType(at string, t string) {
	if t != "" && !slices.Contains(ValueTypes, t) {
		c.add(at, "must be one of %s", strings.Join(ValueTypes, ", "))
	}
}

func (c *checker) value(at string, value Value) {
	if len(value.From) == 0 {
		c.add(at+"/from", "is required")
	}
	c.refs(at+"/from", value.From)
}

// refs checks <read>.<dot path> references.
func (c *checker) refs(at string, refs Strings) {
	if len(refs) > 6 {
		c.add(at, "at most 6 alternatives")
	}
	for _, ref := range refs {
		read, _, _ := strings.Cut(ref, ".")
		if _, ok := c.i.Reads[read]; !ok {
			c.add(at, "%q: there is no read %q", ref, read)
		}
		if !pathPattern.MatchString(ref) {
			c.add(at, "%q is no <read>.<path>", ref)
		}
	}
}

func (c *checker) condition(at string, condition *cartridge.Condition) {
	if condition == nil || c.d == nil {
		return
	}
	c.errs = append(c.errs, cartridge.CheckCondition(c.d, at, *condition)...)
}

func (c *checker) available(at string, when *cartridge.Condition, unavailable *Text) {
	c.condition(at+"/when", when)
	c.optionalText(at+"/unavailable", unavailable)
	if unavailable != nil && when == nil {
		c.add(at+"/unavailable", "needs when")
	}
}

func (c *checker) setting(at string, key string) {
	if key != "" && c.d != nil && !c.d.HasSetting(key) {
		c.add(at, "the definition has no setting %q", key)
	}
}

func (c *checker) source(at string, id string, source Source) {
	if !idPattern.MatchString(id) {
		c.add(at, "the name must match %s", idPattern)
	}
	if (source.Port == "") == (source.ContainerPort == 0) {
		c.add(at, "needs exactly one of port and containerPort")
	}
	if source.ContainerPort < 0 || source.ContainerPort > 65535 {
		c.add(at+"/containerPort", "must be a port")
	}
	if source.Port != "" && c.d != nil && !c.d.HasPort(source.Port) {
		c.add(at+"/port", "the definition has no port %q", source.Port)
	}
	c.setting(at+"/passwordSetting", source.PasswordSetting)
	c.available(at, source.When, source.Unavailable)
	switch source.Kind {
	case SourceHTTP:
		if !slices.Contains([]string{"", "http", "https"}, source.Scheme) {
			c.add(at+"/scheme", "must be http or https")
		}
		if source.Insecure && source.Scheme != "https" {
			c.add(at+"/insecure", "needs scheme: https")
		}
		if source.BasePath != "" && (!strings.HasPrefix(source.BasePath, "/") || strings.HasSuffix(source.BasePath, "/")) {
			c.add(at+"/basePath", "must start with / and not end with it")
		}
		if source.Signing != "" && (source.Signing != "vrage" || source.PasswordSetting == "") {
			c.add(at+"/signing", "must be vrage and needs passwordSetting")
		}
		if source.Dialect != "" {
			c.add(at+"/dialect", "only for rcon")
		}
		for name, value := range source.Headers {
			c.template(at+"/headers/"+name, value, func(name string) bool {
				return strings.HasPrefix(name, "setting.") || name == "token" && source.Login != nil
			})
		}
		if source.Login != nil {
			if !strings.HasPrefix(source.Login.Path, "/") || source.Login.Token == "" {
				c.add(at+"/login", "needs path (starting with /) and token")
			}
		}
	case SourceRcon:
		if !slices.Contains([]string{"", DialectSource, DialectBattlEye}, source.Dialect) {
			c.add(at+"/dialect", "must be source or battleye")
		}
		if source.PasswordSetting == "" {
			c.add(at+"/passwordSetting", "is required")
		}
		// RCON is never switched on for an integration: it works only when the customer did (SPEC §14.4).
		if source.When == nil || source.Unavailable == nil {
			c.add(at, "an rcon source needs when and unavailable: RCON works only when the customer enabled it")
		}
	default:
		c.add(at+"/kind", "must be http or rcon")
	}
}

func (c *checker) sourceRef(at string, id string, kind string) {
	source, ok := c.i.Sources[id]
	if !ok || source.Kind != kind {
		c.add(at+"/source", "there is no %s source %q", kind, id)
	}
}

func (c *checker) http(at string, request HTTPRead, allowed func(string) bool) {
	c.sourceRef(at, request.Source, SourceHTTP)
	if !slices.Contains([]string{"", "GET", "POST", "PUT", "PATCH", "DELETE"}, request.Method) {
		c.add(at+"/method", "must be GET, POST, PUT, PATCH or DELETE")
	}
	if !strings.HasPrefix(request.Path, "/") || strings.HasPrefix(request.Path, "//") {
		c.add(at+"/path", "must start with one /")
	}
	c.template(at+"/path", request.Path, allowed)
	c.jsonTemplates(at+"/body", request.Body, allowed)
}

func (c *checker) jsonTemplates(at string, document any, allowed func(string) bool) {
	switch node := document.(type) {
	case string:
		c.template(at, node, allowed)
	case map[string]any:
		for key, value := range node {
			c.jsonTemplates(at+"/"+key, value, allowed)
		}
	case []any:
		for n, value := range node {
			c.jsonTemplates(fmt.Sprintf("%s/%d", at, n), value, allowed)
		}
	}
}

func onlySettings(name string) bool { return strings.HasPrefix(name, "setting.") }

func (c *checker) read(at string, id string, read Read) {
	if !idPattern.MatchString(id) {
		c.add(at, "the name must match %s", idPattern)
	}
	kinds := 0
	if read.HTTP != nil {
		kinds++
		c.http(at+"/http", *read.HTTP, onlySettings)
	}
	if read.Console != nil {
		kinds++
		c.console(at + "/console")
		c.command(at+"/console/command", read.Console.Command, onlySettings)
		c.pattern(at+"/console/output", read.Console.Output, true)
		c.pattern(at+"/console/end", read.Console.End, false)
		if !read.OnDemand {
			c.add(at+"/onDemand", "a console read must be onDemand: it writes a command to the console")
		}
	}
	if read.Rcon != nil {
		kinds++
		c.sourceRef(at+"/rcon", read.Rcon.Source, SourceRcon)
		c.command(at+"/rcon/command", read.Rcon.Command, onlySettings)
	}
	if read.File != nil {
		kinds++
		c.dataPath(at+"/file/path", read.File.Path)
	}
	if read.Dir != nil {
		kinds++
		c.dataPath(at+"/dir/path", read.Dir.Path)
		c.pattern(at+"/dir/name", read.Dir.Name, false)
		c.pattern(at+"/dir/exclude", read.Dir.Exclude, false)
		if !slices.Contains([]string{"", "file", "dir"}, read.Dir.Type) {
			c.add(at+"/dir/type", "must be file or dir")
		}
	}
	if read.Log != nil {
		kinds++
		c.pattern(at+"/log/pattern", read.Log.Pattern, true)
		c.pattern(at+"/log/clear", read.Log.Clear, false)
	}
	if kinds != 1 {
		c.add(at, "needs exactly one of http, console, rcon, file, dir and log")
	}
	if read.Every != 0 && (read.Every < MinEvery || read.Every > 3600) {
		c.add(at+"/every", "must be %d to 3600 seconds", MinEvery)
	}
	needsParser := read.Console != nil || read.Rcon != nil || read.File != nil
	if needsParser && read.Parse == nil {
		c.add(at+"/parse", "is required for console, rcon and file")
	}
	if (read.Dir != nil || read.Log != nil) && read.Parse != nil {
		c.add(at+"/parse", "not allowed with dir and log")
	}
	if read.Parse != nil {
		c.parser(at+"/parse", *read.Parse)
	}
	c.condition(at+"/when", read.When)
}

func (c *checker) parser(at string, parser Parser) {
	_, adapter := adapters[parser.Format]
	switch {
	case parser.Format == FormatRegex:
		if groups := c.pattern(at+"/pattern", parser.Pattern, true); len(groups) == 0 {
			c.add(at+"/pattern", "needs named groups")
		}
	case parser.Pattern != "" || parser.Each:
		c.add(at, "pattern and each are only for regex")
	case !adapter && !slices.Contains([]string{FormatJSON, FormatLines, FormatINI, FormatText}, parser.Format):
		c.add(at+"/format", "unknown format %q", parser.Format)
	}
}

func (c *checker) console(at string) {
	if c.d != nil && c.d.Run.Console.Via != cartridge.ConsoleStdin && c.d.Run.Console.Via != cartridge.ConsoleRcon {
		c.add(at, "the game has no console (run.console.via)")
	}
}

// pattern checks a regular expression and returns its named groups.
func (c *checker) pattern(at string, pattern string, required bool) []string {
	if pattern == "" {
		if required {
			c.add(at, "is required")
		}
		return nil
	}
	if len(pattern) > maxPattern {
		c.add(at, "at most %d characters", maxPattern)
		return nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		c.add(at, "invalid regular expression: %v", err)
		return nil
	}
	return slices.DeleteFunc(re.SubexpNames(), func(name string) bool { return name == "" })
}

// dataPath checks a path relative to the data directory of the server. Its last segments may be patterns (*, ?).
func (c *checker) dataPath(at string, p string) {
	names, err := placeholders(p)
	if err != nil {
		c.add(at, "%v", err)
	}
	for _, name := range names {
		if key, ok := strings.CutPrefix(name, "setting."); ok {
			c.setting(at, key)
		} else if name != "row.id" && !strings.HasPrefix(name, "row.") && !strings.HasPrefix(name, "input.") {
			c.add(at, "unknown value %s", name)
		}
	}
	plain := placeholder.ReplaceAllString(p, "x")
	if plain == "" || strings.HasPrefix(plain, "/") || strings.Contains(plain, `\`) || path.Clean(plain) != plain || plain == "." || strings.HasPrefix(plain, "..") {
		c.add(at, "%q must be a clean path inside the data directory", p)
	}
	if _, err := path.Match(plain, ""); err != nil {
		c.add(at, "invalid pattern %q", p)
	}
}

func (c *checker) command(at string, command string, allowed func(string) bool) {
	if strings.TrimSpace(command) == "" || strings.ContainsAny(command, "\r\n") {
		c.add(at, "must be one line")
	}
	c.template(at, command, allowed)
}

func (c *checker) template(at string, template string, allowed func(string) bool) {
	if len(template) > maxTemplates {
		c.add(at, "at most %d bytes", maxTemplates)
	}
	names, err := placeholders(template)
	if err != nil {
		c.add(at, "%v", err)
	}
	for _, name := range names {
		if !allowed(name) {
			c.add(at, "unknown value %s", name)
			continue
		}
		if key, ok := strings.CutPrefix(name, "setting."); ok {
			c.setting(at, key)
			// Values of hidden settings are secrets: only the headers and logins of a source may use them.
			if c.d != nil && !strings.HasPrefix(at, "/sources/") {
				if setting := c.d.Setting(key); setting != nil && setting.Type == cartridge.SettingHiddenString {
					c.add(at, "the secret setting %s is only allowed in a source", key)
				}
			}
		}
		if key, ok := strings.CutPrefix(name, "port."); ok && c.d != nil && !c.d.HasPort(key) {
			c.add(at, "the definition has no port %q", key)
		}
	}
}

func (c *checker) table(at string, table Table, needsID bool) {
	if needsID != (table.ID != "") {
		c.add(at+"/id", "only lists and tables have an id")
	}
	if table.Name != nil {
		c.text(at+"/name", *table.Name, 60)
	} else if needsID {
		c.add(at+"/name", "is required")
	}
	c.optionalText(at+"/description", table.Description)
	c.optionalText(at+"/empty", table.Empty)
	c.optionalText(at+"/notEmpty", table.NotEmpty)
	if table.Icon != "" && !iconPattern.MatchString(table.Icon) {
		c.add(at+"/icon", "must be the name of a Lucide icon")
	}
	c.available(at, table.When, table.Unavailable)
	if len(table.From) == 0 {
		c.add(at, "needs from or file")
	}
	c.refs(at+"/from", table.From)
	if len(table.Columns) > MaxColumns {
		c.add(at+"/columns", "at most %d", MaxColumns)
	}
	columns := map[string]bool{"id": true, "name": true}
	for n, column := range table.Columns {
		columnAt := fmt.Sprintf("%s/columns/%d", at, n)
		c.unique(columns, columnAt, column.ID)
		c.text(columnAt+"/name", column.Name, 40)
		c.valueType(columnAt+"/type", column.Type)
		if !pathPattern.MatchString(column.Path) {
			c.add(columnAt+"/path", "must be a dot path")
		}
	}
	if table.Active != nil {
		if table.Active.Setting == "" {
			c.add(at+"/active/setting", "is required")
		}
		c.setting(at+"/active/setting", table.Active.Setting)
	}
	if table.Add != nil {
		c.action(at+"/add", *table.Add, nil)
	}
	c.items(at+"/actions", len(table.Actions))
	seen := map[string]bool{"add": true}
	for n, action := range table.Actions {
		actionAt := fmt.Sprintf("%s/actions/%d", at, n)
		c.unique(seen, actionAt, action.ID)
		c.action(actionAt, action, columns)
	}
}

func (c *checker) input(at string, input Input, needsID bool) {
	if needsID && !idPattern.MatchString(input.ID) {
		c.add(at+"/id", "must match %s", idPattern)
	}
	c.text(at+"/name", input.Name, 60)
	c.optionalText(at+"/description", input.Description)
	if input.Type != "" && !slices.Contains(InputTypes, input.Type) {
		c.add(at+"/type", "must be one of %s", strings.Join(InputTypes, ", "))
	}
	c.pattern(at+"/pattern", input.Pattern, false)
	if (input.Type == "select") != (len(input.Options) > 0) {
		c.add(at+"/options", "needed for select and only there")
	}
	for n, option := range input.Options {
		c.text(fmt.Sprintf("%s/options/%d/name", at, n), option.Name, 60)
	}
	if input.Default != nil {
		if _, err := checkInput(input, *input.Default); err != nil {
			c.add(at+"/default", "is no valid value")
		}
	}
}

// action checks an action. row holds the values of the row, nil for an action without a row.
func (c *checker) action(at string, action Action, row map[string]bool) {
	c.head(at, action.Name, action.Description, action.Icon)
	c.optionalText(at+"/confirm", action.Confirm)
	c.available(at, action.When, action.Unavailable)
	if action.Permission != "" && !slices.Contains(permissions, action.Permission) {
		c.add(at+"/permission", "must be moderate, world or console")
	}
	if len(action.Inputs) > MaxInputs {
		c.add(at+"/inputs", "at most %d", MaxInputs)
	}
	inputs := map[string]bool{}
	for n, input := range action.Inputs {
		inputAt := fmt.Sprintf("%s/inputs/%d", at, n)
		c.input(inputAt, input, true)
		if inputs[input.ID] {
			c.add(inputAt+"/id", "%q is used twice", input.ID)
		}
		inputs[input.ID] = true
	}
	allowed := func(name string) bool {
		if id, ok := strings.CutPrefix(name, "input."); ok {
			return inputs[id]
		}
		if id, ok := strings.CutPrefix(name, "row."); ok {
			return row[id]
		}
		return strings.HasPrefix(name, "setting.")
	}
	world := action.Permission == PermissionWorld
	switch action.Backup {
	case "", BackupOptional, BackupNone:
		if action.Backup != "" && !action.Offline && !action.ChangesFiles() {
			c.add(at+"/backup", "only for an action that is offline, deletes or copies files")
		}
	default:
		c.add(at+"/backup", "must be optional or none")
	}
	for key, value := range action.Settings {
		c.setting(at+"/settings/"+key, key)
		c.template(at+"/settings/"+key, value, allowed)
	}
	if len(action.Settings) > 0 && !world {
		c.add(at+"/permission", "an action with settings needs permission: world")
	}
	if (action.Offline || action.Restart) && !world && action.Permission != PermissionConsole {
		c.add(at+"/permission", "an action with offline or restart needs permission: world, or console for a rank")
	}
	if len(action.Run) == 0 && len(action.Settings) == 0 && !action.Restart {
		c.add(at+"/run", "is required")
	}
	if len(action.Run) > MaxSteps {
		c.add(at+"/run", "at most %d steps", MaxSteps)
	}
	for n, step := range action.Run {
		stepAt := fmt.Sprintf("%s/run/%d", at, n)
		kinds := 0
		live := false
		if step.OnlyRunning && step.Console == "" {
			c.add(stepAt+"/onlyRunning", "only for console")
		}
		if step.Console != "" {
			kinds, live = kinds+1, !step.OnlyRunning
			c.console(stepAt)
			c.command(stepAt+"/console", step.Console, allowed)
		}
		if check := step.ConsoleCheck; check != nil {
			kinds, live = kinds+1, true
			c.console(stepAt)
			c.command(stepAt+"/consoleCheck/command", check.Command, allowed)
			c.pattern(stepAt+"/consoleCheck/success", check.Success, false)
			c.pattern(stepAt+"/consoleCheck/failure", check.Failure, false)
			if check.Success == "" && check.Failure == "" {
				c.add(stepAt+"/consoleCheck", "needs success or failure")
			}
		}
		if step.HTTP != nil {
			kinds, live = kinds+1, true
			c.http(stepAt+"/http", *step.HTTP, allowed)
		}
		if step.Rcon != nil {
			kinds, live = kinds+1, true
			c.sourceRef(stepAt+"/rcon", step.Rcon.Source, SourceRcon)
			c.command(stepAt+"/rcon/command", step.Rcon.Command, allowed)
		}
		if step.ListFile != nil {
			kinds++
			c.dataPath(stepAt+"/listFile/path", step.ListFile.Path)
			if (step.ListFile.Add == "") == (step.ListFile.Remove == "") {
				c.add(stepAt+"/listFile", "needs exactly one of add and remove")
			}
			c.template(stepAt+"/listFile", step.ListFile.Add+step.ListFile.Remove, allowed)
		}
		if step.JSONList != nil {
			kinds++
			c.dataPath(stepAt+"/jsonList/path", step.JSONList.Path)
			if (step.JSONList.Add == nil) == (step.JSONList.Remove == "") {
				c.add(stepAt+"/jsonList", "needs exactly one of add and remove")
			}
			c.jsonTemplates(stepAt+"/jsonList/add", step.JSONList.Add, allowed)
			c.template(stepAt+"/jsonList/remove", step.JSONList.Remove, allowed)
		}
		if len(step.Delete) > 0 {
			kinds++
			for _, p := range step.Delete {
				c.dataPath(stepAt+"/delete", p)
				c.template(stepAt+"/delete", p, allowed)
			}
		}
		if step.Copy != nil {
			kinds++
			for _, p := range []string{step.Copy.From, step.Copy.To} {
				c.dataPath(stepAt+"/copy", p)
				c.template(stepAt+"/copy", p, allowed)
				if strings.ContainsAny(p, "*?[") {
					c.add(stepAt+"/copy", "must not be a pattern")
				}
			}
		}
		if step.Wait != 0 {
			kinds++
			if step.Wait < 1 || step.Wait > 30 {
				c.add(stepAt+"/wait", "must be 1 to 30 seconds")
			}
		}
		if kinds != 1 {
			c.add(stepAt, "needs exactly one step")
		}
		if live && action.Offline {
			c.add(stepAt, "an offline action cannot talk to the game")
		}
		// The backups of the game are copies: without one, the world is still there.
		if action.Backup == BackupNone && (len(step.Delete) > 0 && !strings.HasPrefix(at, "/backups/") || step.Copy != nil && !step.Copy.New) {
			c.add(at+"/backup", "none is not allowed for an action that deletes or replaces files")
		}
		if (len(step.Delete) > 0 || step.Copy != nil) && !world {
			c.add(at+"/permission", "an action that deletes or copies files needs permission: world")
		}
	}
}

func (c *checker) gameMap() {
	m := c.i.Map
	if m == nil {
		return
	}
	table := c.i.table(m.Table)
	if table == nil {
		c.add("/map/table", "there is no table %q (players, worlds, backups, lists.<id>, tables.<id>)", m.Table)
		return
	}
	for _, id := range []string{m.X, m.Y} {
		if !slices.ContainsFunc(table.Columns, func(column Column) bool { return column.ID == id && column.Sensitive }) {
			c.add("/map", "%s must be a sensitive column of %s", id, m.Table)
		}
	}
	if len(m.Bounds) != 4 || m.Bounds[0] >= m.Bounds[2] || m.Bounds[1] >= m.Bounds[3] {
		c.add("/map/bounds", "must be [minX, minY, maxX, maxY]")
	}
}

func findPort(d *cartridge.Definition, identifier string) *cartridge.Port {
	for n := range d.Ports {
		if d.Ports[n].Identifier == identifier {
			return &d.Ports[n]
		}
	}
	return nil
}
