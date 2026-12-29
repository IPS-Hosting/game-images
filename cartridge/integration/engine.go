package integration

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/ips-hosting/game-images/cartridge"
)

const (
	defaultEvery = 15 * time.Second
	readTimeout  = 8 * time.Second
	maxReadSize  = 4 << 20
	// maxBackoff is the longest pause before a read that failed is tried again.
	maxBackoff = 2 * time.Minute
	// maxEvents are the events that are kept per server, maxEventTail the end of a log file that is read for them.
	maxEvents    = 200
	maxEventTail = 256 << 10
	// answerIdle ends the answer of a console command without an end pattern.
	answerIdle    = 700 * time.Millisecond
	answerTimeout = 5 * time.Second
	checkTimeout  = 6 * time.Second
)

var (
	// ErrNotRunning is returned for an action that needs a running server.
	ErrNotRunning = errors.New("the server is not running")
	// ErrUnavailable is returned for an action that the settings of the server do not allow.
	ErrUnavailable = errors.New("not available with the settings of this server")
	// ErrUnknownAction and ErrUnknownRow are returned for a reference that does not exist (any more).
	ErrUnknownAction = errors.New("unknown action")
	ErrUnknownRow    = errors.New("the entry does not exist any more")
	// ErrExists is a copy to a new name that already exists.
	ErrExists = errors.New("an entry with this name already exists")
)

// ActionError is the answer of a game that refused an action. Message comes from the game and is shown to the customer.
type ActionError struct{ Message string }

func (e *ActionError) Error() string { return "the game refused: " + e.Message }

// Entry is a file or a directory of the server.
type Entry struct {
	// Path is relative to the data directory, with slashes.
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Dir      bool      `json:"dir,omitempty"`
}

// Host connects the engine to one server. Every path is relative to the data directory of the server and must never
// leave it, also not over a symbolic link.
type Host interface {
	// Values are the resolved settings and the ports of the server.
	Values() Values
	// Address returns host:port for a port of the running container.
	Address(ctx context.Context, containerPort int) (string, error)
	// SendCommand sends a command to the console. The lines of the console reach the engine through ConsoleLine.
	SendCommand(ctx context.Context, command string) error
	// ReadFile returns at most the last limit bytes of a file and its modification time.
	ReadFile(name string, limit int64) ([]byte, time.Time, error)
	// Glob returns the entries that match a pattern (path.Match per segment).
	Glob(pattern string) ([]Entry, error)
	WriteFile(name string, content []byte) error
	// Remove removes a file or a directory with its content, Copy replaces to with a copy of from.
	Remove(name string) error
	Copy(from string, to string) error
}

// Values are the facts of a server that an integration may use.
type Values struct {
	// Settings are the resolved values by key: the current value, else the default (cartridge.ResolveSettings).
	Settings map[string]string
	// Ports are the ports by identifier.
	Ports map[string]cartridge.PortInfo
	IPv4  string
}

// Engine reads the state of one server and runs its actions. It is safe for concurrent use.
type Engine struct {
	integration *Integration
	host        Host
	now         func() time.Time

	events []compiledEvent
	logs   map[string]compiledLog

	consoleMu sync.Mutex // one console command with an answer at a time

	mu       sync.Mutex
	capture  *capture
	reads    map[string]*cachedRead
	logDocs  map[string]any
	recorded []RecordedEvent
	tokens   map[string]string
}

type compiledEvent struct {
	event   Event
	pattern *regexp.Regexp
}

type compiledLog struct{ pattern, clear *regexp.Regexp }

type cachedRead struct {
	mu       sync.Mutex
	document any
	at       time.Time
	err      error
	failures int
	retryAt  time.Time
}

// New returns the engine of a parsed integration.
func New(i *Integration, host Host) *Engine {
	e := &Engine{
		integration: i, host: host, now: time.Now,
		reads: map[string]*cachedRead{}, logs: map[string]compiledLog{}, logDocs: map[string]any{}, tokens: map[string]string{},
	}
	for _, event := range i.Events {
		if event.File == "" {
			e.events = append(e.events, compiledEvent{event: event, pattern: regexp.MustCompile(event.Pattern)})
		}
	}
	for id, read := range i.Reads {
		e.reads[id] = &cachedRead{}
		if read.Log != nil {
			log := compiledLog{pattern: regexp.MustCompile(read.Log.Pattern)}
			if read.Log.Clear != "" {
				log.clear = regexp.MustCompile(read.Log.Clear)
			}
			e.logs[id] = log
		}
	}
	return e
}

// Integration returns the integration of the engine.
func (e *Engine) Integration() *Integration { return e.integration }

// Reset forgets everything of the last run. The host calls it when the server starts.
func (e *Engine) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.logDocs = map[string]any{}
	e.tokens = map[string]string{}
	for id := range e.reads {
		e.reads[id] = &cachedRead{}
	}
}

// capture collects the answer of a console command.
type capture struct {
	command string
	output  *regexp.Regexp // lines of the answer, hidden from the customer
	end     *regexp.Regexp
	lines   chan string
	ended   chan struct{}
	once    sync.Once
}

// ConsoleLine takes one line of the console, without escape sequences. It returns true for a line that only answers a
// command of the engine: the host leaves it out of the console of the customer. at is zero for a line of the past.
func (e *Engine) ConsoleLine(line string, at time.Time) (hide bool) {
	line = strings.TrimRight(line, "\r\n")
	e.mu.Lock()
	defer e.mu.Unlock()
	if c := e.capture; c != nil {
		if c.output != nil && isEcho(line, c.command) {
			return true
		}
		ended := c.end != nil && c.end.MatchString(line)
		if ended || c.output == nil || c.output.MatchString(line) {
			select {
			case c.lines <- line:
			default:
			}
			if ended {
				c.once.Do(func() { close(c.ended) })
			}
			if c.output != nil {
				return true
			}
		}
	}
	for id, log := range e.logs {
		if log.clear != nil && log.clear.MatchString(line) {
			delete(e.logDocs, id)
		}
		if match := log.pattern.FindStringSubmatch(line); match != nil {
			e.logDocs[id] = groups(log.pattern, match)
		}
	}
	for _, event := range e.events {
		if match := event.pattern.FindStringSubmatch(line); match != nil {
			e.recorded = append(e.recorded, newEvent(event.event, groups(event.pattern, match), at))
			if len(e.recorded) > maxEvents {
				e.recorded = slices.Delete(e.recorded, 0, len(e.recorded)-maxEvents)
			}
			break
		}
	}
	return false
}

// isEcho reports whether the line is the command itself, as the terminal or the game repeats it, maybe
// after a prompt or a time: [2026-12-27 22:23:06] > players.
func isEcho(line string, command string) bool {
	prompt, ok := strings.CutSuffix(strings.TrimSpace(line), command)
	return ok && !strings.ContainsFunc(prompt, unicode.IsLetter)
}

// Event is one event of a server.
type RecordedEvent struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text Text   `json:"text"`
	// Time is in milliseconds since the epoch, 0 when it is not known.
	Time int64 `json:"time,omitempty"`
}

func newEvent(event Event, fields map[string]any, at time.Time) RecordedEvent {
	values := map[string]string{}
	names, _ := placeholders(event.Text.De + event.Text.En)
	for _, name := range names {
		values[name] = ""
	}
	for name, value := range fields {
		values[name] = asText(value)
	}
	de, _ := expand(event.Text.De, values, nil)
	en, _ := expand(event.Text.En, values, nil)
	recorded := RecordedEvent{ID: event.ID, Kind: event.Kind, Text: Text{De: clamp(de), En: clamp(en)}}
	if !at.IsZero() {
		recorded.Time = at.UnixMilli()
	}
	return recorded
}

// command sends a console command and waits for its answer.
func (e *Engine) command(ctx context.Context, command string, output, end *regexp.Regexp, done func(line string) bool, timeout time.Duration) ([]string, error) {
	e.consoleMu.Lock()
	defer e.consoleMu.Unlock()
	c := &capture{command: command, output: output, end: end, lines: make(chan string, 4096), ended: make(chan struct{})}
	e.mu.Lock()
	e.capture = c
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.capture = nil
		e.mu.Unlock()
	}()
	if err := e.host.SendCommand(ctx, command); err != nil {
		return nil, err
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	idle := time.NewTimer(timeout)
	defer idle.Stop()
	var lines []string
	ended := c.ended
	for {
		select {
		case line := <-c.lines:
			lines = append(lines, line)
			if done != nil && done(line) {
				return lines, nil
			}
			if end == nil && done == nil {
				idle.Reset(answerIdle)
			}
		case <-ended:
			// Lines before the end are in the channel already.
			ended = nil
			idle.Reset(0)
		case <-idle.C:
			if len(c.lines) > 0 {
				idle.Reset(0)
				continue
			}
			return lines, nil
		case <-deadline.C:
			return lines, nil
		case <-ctx.Done():
			return lines, ctx.Err()
		}
	}
}

// available reports whether a condition holds; nil always does.
func available(condition *cartridge.Condition, settings map[string]string) bool {
	return condition == nil || cartridge.EvalCondition(*condition, settings)
}

// sourceOf returns the source a read or a step uses, "" for the console and files.
func (r Read) source() string {
	switch {
	case r.HTTP != nil:
		return r.HTTP.Source
	case r.Rcon != nil:
		return r.Rcon.Source
	}
	return ""
}

// needsServer reports whether the read works only while the server runs.
func (r Read) needsServer() bool { return r.File == nil && r.Dir == nil }

// read returns the document of a read. fresh skips the cache.
func (e *Engine) read(ctx context.Context, id string, values Values, running bool, fresh bool) (any, error) {
	read := e.integration.Reads[id]
	if read.needsServer() && !running {
		return nil, ErrNotRunning
	}
	if !available(read.When, values.Settings) {
		return nil, ErrUnavailable
	}
	if source := read.source(); source != "" && !available(e.integration.Sources[source].When, values.Settings) {
		return nil, ErrUnavailable
	}
	if read.Log != nil {
		e.mu.Lock()
		defer e.mu.Unlock()
		if document, ok := e.logDocs[id]; ok {
			return document, nil
		}
		return nil, errNoAnswer
	}
	e.mu.Lock()
	state := e.reads[id]
	e.mu.Unlock()

	state.mu.Lock()
	defer state.mu.Unlock()
	every := time.Duration(read.Every) * time.Second
	if every == 0 {
		every = defaultEvery
	}
	now := e.now()
	if !fresh {
		// A little earlier than due, so that a caller with the same interval does not miss every second turn.
		if state.err == nil && !state.at.IsZero() && now.Sub(state.at) < every-time.Second {
			return state.document, nil
		}
		if state.err != nil && now.Before(state.retryAt) {
			return nil, state.err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	document, err := e.fetch(ctx, read, values)
	state.at, state.document, state.err = e.now(), document, err
	if err != nil {
		state.document = nil
		state.failures++
		state.retryAt = state.at.Add(min(every<<min(state.failures-1, 5), maxBackoff))
		return nil, err
	}
	state.failures = 0
	return document, nil
}

func (e *Engine) fetch(ctx context.Context, read Read, values Values) (any, error) {
	settings := settingValues(values.Settings)
	switch {
	case read.HTTP != nil:
		body, err := e.request(ctx, *read.HTTP, values, settings, nil)
		if err != nil {
			return nil, err
		}
		return read.Parse.parse(body)
	case read.Rcon != nil:
		command, err := expand(read.Rcon.Command, settings, escapeCommand)
		if err != nil {
			return nil, err
		}
		answer, err := e.rcon(ctx, read.Rcon.Source, command, values)
		if err != nil {
			return nil, err
		}
		return read.Parse.parse([]byte(answer))
	case read.Console != nil:
		command, err := expand(read.Console.Command, settings, escapeCommand)
		if err != nil {
			return nil, err
		}
		var end *regexp.Regexp
		if read.Console.End != "" {
			end = regexp.MustCompile(read.Console.End)
		}
		lines, err := e.command(ctx, command, regexp.MustCompile(read.Console.Output), end, nil, answerTimeout)
		if err != nil {
			return nil, err
		}
		if len(lines) == 0 {
			return nil, errNoAnswer
		}
		return read.Parse.parse([]byte(strings.Join(lines, "\n")))
	case read.File != nil:
		return e.readFile(*read.File, read.Parse, settings)
	case read.Dir != nil:
		return e.readDir(*read.Dir, settings)
	}
	return nil, errNoAnswer
}

func (e *Engine) readFile(file FileRead, parser *Parser, settings map[string]string) (any, error) {
	name, err := expand(file.Path, settings, escapePath)
	if err != nil {
		return nil, err
	}
	entries, err := e.host.Glob(name)
	if err != nil {
		return nil, err
	}
	entries = slices.DeleteFunc(entries, func(entry Entry) bool { return entry.Dir })
	if len(entries) == 0 {
		return nil, errMissingFile
	}
	newest := slices.MaxFunc(entries, func(a, b Entry) int { return a.Modified.Compare(b.Modified) })
	if newest.Size > maxReadSize {
		return nil, fmt.Errorf("%s is too large", newest.Path)
	}
	content, modified, err := e.host.ReadFile(newest.Path, maxReadSize)
	if err != nil {
		return nil, err
	}
	if file.MaxAge > 0 && e.now().Sub(modified) > time.Duration(file.MaxAge)*time.Second {
		return nil, errNoAnswer
	}
	return parser.parse(content)
}

func (e *Engine) readDir(dir DirRead, settings map[string]string) (any, error) {
	pattern, err := expand(dir.Path, settings, escapePath)
	if err != nil {
		return nil, err
	}
	entries, err := e.host.Glob(pattern)
	if err != nil {
		return nil, err
	}
	var name, exclude *regexp.Regexp
	if dir.Name != "" {
		name = regexp.MustCompile(dir.Name)
	}
	if dir.Exclude != "" {
		exclude = regexp.MustCompile(dir.Exclude)
	}
	slices.SortStableFunc(entries, func(a, b Entry) int { return b.Modified.Compare(a.Modified) })
	list := []any{}
	for _, entry := range entries {
		if dir.Type == "file" && entry.Dir || dir.Type == "dir" && !entry.Dir || len(list) >= maxRows {
			continue
		}
		if exclude != nil && exclude.MatchString(entryLabel(entry, dir.Exclude)) {
			continue
		}
		label, document := path.Base(entry.Path), map[string]any{}
		if name != nil {
			label = entryLabel(entry, dir.Name)
			match := name.FindStringSubmatch(label)
			if match == nil {
				continue
			}
			if len(match) > 1 {
				label = match[1]
			}
			document = groups(name, match)
		}
		maps.Copy(document, map[string]any{"path": entry.Path, "size": float64(entry.Size), "modified": float64(entry.Modified.UnixMilli())})
		if _, ok := document["name"]; !ok {
			document["name"] = label
		}
		list = append(list, document)
	}
	return map[string]any{"entries": list}, nil
}

// entryLabel returns what a pattern of a DirRead is matched with: the file name, or the path when it has a slash.
func entryLabel(entry Entry, pattern string) string {
	if strings.Contains(pattern, "/") {
		return entry.Path
	}
	return path.Base(entry.Path)
}

// escapePath makes a value safe as a part of a path: it cannot add a segment or a pattern.
func escapePath(value string) (string, error) {
	if value == "" || value == "." || value == ".." || strings.ContainsAny(value, `/\*?[`) {
		return "", ErrInvalidInput
	}
	return escapeLine(value)
}

func settingValues(settings map[string]string) map[string]string {
	values := make(map[string]string, len(settings))
	for key, value := range settings {
		values["setting."+key] = value
	}
	return values
}

// Reasons why a block of State has no value.
const (
	ReasonOffline     = "offline"     // the server does not run
	ReasonUnavailable = "unavailable" // a setting is missing, see State.Unavailable
	ReasonNoAnswer    = "noAnswer"    // the game did not answer (yet)
)

// State is what the panel shows of a server. Blocks and values without a value are left out.
type State struct {
	Time    int64 `json:"time"`
	Running bool  `json:"running"`
	// Tables are the tables by reference: players, worlds, backups, lists.<id>, tables.<id>.
	Tables  map[string]TableState `json:"tables,omitempty"`
	Facts   map[string]any        `json:"facts,omitempty"`
	Metrics map[string]float64    `json:"metrics,omitempty"`
	Join    map[string]string     `json:"join,omitempty"`
	// Setup are the setup steps that apply to the server, with their code.
	Setup     map[string]SetupState `json:"setup,omitempty"`
	Web       []string              `json:"web,omitempty"`
	Events    []RecordedEvent       `json:"events,omitempty"`
	Artifacts map[string][]Entry    `json:"artifacts,omitempty"`
	// Unavailable are the tables, web interfaces and actions that the settings do not allow, by reference, with what
	// the customer has to do. The text may be empty.
	Unavailable map[string]Text `json:"unavailable,omitempty"`
}

// TableState are the rows of a table, or the reason why there are none.
type TableState struct {
	Rows   []Row  `json:"rows"`
	Reason string `json:"reason,omitempty"`
}

// isSet reports whether the game has a value that is not false, 0 or empty.
func isSet(value any) bool {
	switch typed(scalar(value), "boolean") {
	case true:
		return true
	case false:
		return false
	}
	return asText(value) != ""
}

// SetupState is the state of a setup step.
type SetupState struct {
	Done bool   `json:"done"`
	Code string `json:"code,omitempty"`
}

// ForViewer returns the state without the values that only users who may moderate see.
func (s *State) ForViewer(i *Integration) *State {
	viewer := *s
	viewer.Tables = maps.Clone(s.Tables)
	// With the code of a login somebody could connect the server to an account of their own.
	viewer.Setup = maps.Clone(s.Setup)
	for id, state := range viewer.Setup {
		state.Code = ""
		viewer.Setup[id] = state
	}
	i.eachTable(func(ref string, table *Table) {
		state, ok := viewer.Tables[ref]
		if !ok || !slices.ContainsFunc(table.Columns, func(c Column) bool { return c.Sensitive }) {
			return
		}
		rows := make([]Row, len(state.Rows))
		for n, row := range state.Rows {
			row.Cells = maps.Clone(row.Cells)
			for _, column := range table.Columns {
				if column.Sensitive {
					delete(row.Cells, column.ID)
				}
			}
			rows[n] = row
		}
		state.Rows = rows
		viewer.Tables[ref] = state
	})
	return &viewer
}

// Metrics reads only the metrics of a running server. It never writes to the console.
func (e *Engine) Metrics(ctx context.Context) map[string]float64 {
	values := e.host.Values()
	needed := map[string]bool{}
	for _, metric := range e.integration.Metrics {
		for _, ref := range metric.From {
			id, _, _ := strings.Cut(ref, ".")
			if !e.integration.Reads[id].OnDemand {
				needed[id] = true
			}
		}
	}
	docs, _ := e.readAll(ctx, needed, values, true)
	return e.metrics(docs, values)
}

func (e *Engine) metrics(docs documents, values Values) map[string]float64 {
	metrics := map[string]float64{}
	for _, metric := range e.integration.Metrics {
		if !available(metric.When, values.Settings) {
			continue
		}
		if n, ok := asNumber(metric.Value.resolve(docs)); ok {
			metrics[metric.ID] = n
		}
	}
	return metrics
}

// readAll reads the given reads at the same time (nil: all) and returns their documents and errors.
func (e *Engine) readAll(ctx context.Context, needed map[string]bool, values Values, running bool) (documents, map[string]error) {
	var mu sync.Mutex
	var group sync.WaitGroup
	docs, errs := documents{}, map[string]error{}
	for id := range e.integration.Reads {
		if needed != nil && !needed[id] {
			continue
		}
		group.Go(func() {
			document, err := e.read(ctx, id, values, running, false)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs[id] = err
			} else {
				docs[id] = document
			}
		})
	}
	group.Wait()
	return docs, errs
}

// State reads the state for the panel. It reads nothing that is not due (Read.Every).
func (e *Engine) State(ctx context.Context, running bool) *State {
	i := e.integration
	values := e.host.Values()
	docs, errs := e.readState(ctx, values, running)
	state := &State{
		Time: e.now().UnixMilli(), Running: running, Tables: map[string]TableState{}, Facts: map[string]any{},
		Join: map[string]string{}, Setup: map[string]SetupState{}, Artifacts: map[string][]Entry{}, Unavailable: map[string]Text{},
	}
	reason := func(refs Strings) string {
		reason := ReasonNoAnswer
		for _, ref := range refs {
			id, _, _ := strings.Cut(ref, ".")
			switch {
			case errors.Is(errs[id], errMissingFile):
				// A list or a save that does not exist yet is empty.
				return ""
			case errors.Is(errs[id], ErrNotRunning):
				return ReasonOffline
			case errors.Is(errs[id], ErrUnavailable):
				reason = ReasonUnavailable
			}
		}
		return reason
	}
	i.eachTable(func(ref string, table *Table) {
		if !available(table.When, values.Settings) {
			state.Unavailable[ref] = textOr(table.Unavailable)
			return
		}
		rows, ok := table.rows(docs, values.Settings)
		if !ok {
			why := reason(table.From)
			state.Tables[ref] = TableState{Rows: []Row{}, Reason: why}
			if why == ReasonUnavailable {
				state.Unavailable[ref] = e.sourceText(table.From, values)
			}
			return
		}
		state.Tables[ref] = TableState{Rows: rows}
	})
	for _, fact := range i.Facts {
		if available(fact.When, values.Settings) {
			if value := typed(fact.Value.resolve(docs), fact.Type); value != nil {
				state.Facts[fact.ID] = value
			}
		}
	}
	if running {
		state.Metrics = e.metrics(docs, values)
	}
	for _, web := range i.Web {
		if available(web.When, values.Settings) {
			state.Web = append(state.Web, web.ID)
		} else {
			state.Unavailable["web."+web.ID] = textOr(web.Unavailable)
		}
	}
	e.joins(state, docs, values)
	for _, setup := range i.Setup {
		if !available(setup.When, values.Settings) {
			continue
		}
		done := setup.Done != nil && cartridge.EvalCondition(*setup.Done, values.Settings)
		if !done && len(setup.DoneFrom) > 0 {
			done = isSet(docs.resolve(setup.DoneFrom))
		}
		if !done && len(setup.OpenFrom) > 0 {
			// Without an answer, e.g. of a stopped server, nobody is sent through the step again.
			done = !isSet(docs.resolve(setup.OpenFrom))
		}
		state.Setup[setup.ID] = SetupState{Done: done, Code: asText(docs.resolve(setup.Code))}
	}
	i.eachAction(func(ref string, action *Action, _ *Table) {
		if text, ok := e.unavailable(action, values); !ok {
			state.Unavailable[ref] = text
		}
	})
	e.mu.Lock()
	state.Events = slices.Clone(e.recorded)
	e.mu.Unlock()
	state.Events = append(e.fileEvents(), state.Events...)
	settings := settingValues(values.Settings)
	for _, artifact := range i.Artifacts {
		var entries []Entry
		for _, p := range artifact.Path {
			pattern, err := expand(p, settings, escapePath)
			if err != nil {
				continue
			}
			found, err := e.host.Glob(pattern)
			if err == nil {
				entries = append(entries, found...)
			}
		}
		slices.SortStableFunc(entries, func(a, b Entry) int { return b.Modified.Compare(a.Modified) })
		if len(entries) > 50 {
			entries = entries[:50]
		}
		if len(entries) > 0 {
			state.Artifacts[artifact.ID] = entries
		}
	}
	return state
}

// readState reads what the state needs in two steps: first everything but the console, then the console reads whose
// alternatives had no value. A helper with a status file therefore keeps the console of the customer free.
func (e *Engine) readState(ctx context.Context, values Values, running bool) (documents, map[string]error) {
	var refs []Strings
	e.integration.eachTable(func(_ string, table *Table) {
		if available(table.When, values.Settings) {
			refs = append(refs, table.From)
		}
	})
	for _, fact := range e.integration.Facts {
		if available(fact.When, values.Settings) {
			refs = append(refs, fact.From)
		}
	}
	for _, metric := range e.integration.Metrics {
		if available(metric.When, values.Settings) {
			refs = append(refs, metric.From)
		}
	}
	for _, join := range e.integration.Join {
		refs = append(refs, join.From)
	}
	for _, setup := range e.integration.Setup {
		refs = append(refs, setup.DoneFrom, setup.OpenFrom, setup.Code)
	}
	first, second := map[string]bool{}, map[string]bool{}
	for _, alternatives := range refs {
		for _, ref := range alternatives {
			id, _, _ := strings.Cut(ref, ".")
			if e.integration.Reads[id].Console == nil {
				first[id] = true
			}
		}
	}
	docs, errs := e.readAll(ctx, first, values, running)
	for _, alternatives := range refs {
		for n, ref := range alternatives {
			id, _, _ := strings.Cut(ref, ".")
			if e.integration.Reads[id].Console != nil && docs.resolve(alternatives[:n]) == nil {
				second[id] = true
			}
		}
	}
	if len(second) > 0 {
		moreDocs, moreErrs := e.readAll(ctx, second, values, running)
		maps.Copy(docs, moreDocs)
		maps.Copy(errs, moreErrs)
	}
	return docs, errs
}

func textOr(text *Text) Text {
	if text == nil {
		return Text{}
	}
	return *text
}

// sourceText returns what the customer has to do for the first source that is not available.
func (e *Engine) sourceText(refs Strings, values Values) Text {
	for _, ref := range refs {
		id, _, _ := strings.Cut(ref, ".")
		if source, ok := e.integration.Sources[e.integration.Reads[id].source()]; ok && !available(source.When, values.Settings) {
			return textOr(source.Unavailable)
		}
	}
	return Text{}
}

// unavailable reports whether the settings allow an action.
func (e *Engine) unavailable(action *Action, values Values) (Text, bool) {
	if !available(action.When, values.Settings) {
		return textOr(action.Unavailable), false
	}
	for _, step := range action.Run {
		id := ""
		switch {
		case step.HTTP != nil:
			id = step.HTTP.Source
		case step.Rcon != nil:
			id = step.Rcon.Source
		}
		if source, ok := e.integration.Sources[id]; ok && !available(source.When, values.Settings) {
			return textOr(source.Unavailable), false
		}
	}
	return Text{}, true
}

func (e *Engine) joins(state *State, docs documents, values Values) {
	for _, join := range e.integration.Join {
		if !available(join.When, values.Settings) {
			continue
		}
		insert := settingValues(values.Settings)
		insert["server.ip"] = values.IPv4
		for id, port := range values.Ports {
			insert["port."+id] = fmt.Sprint(port.Exposed)
		}
		text := join.Text
		if len(join.From) > 0 {
			value := asText(docs.resolve(join.From))
			if value == "" {
				continue
			}
			insert["value"] = value
			if text == "" {
				text = "{{ value }}"
			}
		}
		if result, err := expand(text, insert, nil); err == nil && result != "" {
			state.Join[join.ID] = result
		}
	}
}

// fileEvents reads the events of log files of the game: the end of the newest file of each.
func (e *Engine) fileEvents() []RecordedEvent {
	var result []RecordedEvent
	files := map[string][]compiledEvent{}
	for _, event := range e.integration.Events {
		if event.File != "" {
			files[event.File] = append(files[event.File], compiledEvent{event: event, pattern: regexp.MustCompile(event.Pattern)})
		}
	}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		entries, err := e.host.Glob(file)
		if err != nil || len(entries) == 0 {
			continue
		}
		newest := slices.MaxFunc(entries, func(a, b Entry) int { return a.Modified.Compare(b.Modified) })
		content, _, err := e.host.ReadFile(newest.Path, maxEventTail)
		if err != nil {
			continue
		}
		var found []RecordedEvent
		for _, line := range strings.Split(strings.ToValidUTF8(string(content), ""), "\n") {
			for _, event := range files[file] {
				if match := event.pattern.FindStringSubmatch(strings.TrimRight(line, "\r")); match != nil {
					found = append(found, newEvent(event.event, groups(event.pattern, match), time.Time{}))
					break
				}
			}
		}
		if len(found) > maxEvents {
			found = found[len(found)-maxEvents:]
		}
		result = append(result, found...)
	}
	return result
}

// Problems returns the last error of every read that failed, for the log of the host.
func (e *Engine) Problems() map[string]error {
	e.mu.Lock()
	reads := maps.Clone(e.reads)
	e.mu.Unlock()
	problems := map[string]error{}
	for id, read := range reads {
		read.mu.Lock()
		if read.err != nil {
			problems[id] = read.err
		}
		read.mu.Unlock()
	}
	return problems
}
