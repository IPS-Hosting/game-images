package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
)

// Call is an action a user runs.
type Call struct {
	// Action is the reference of the action: actions.<id>, players.<id>, lists.<id>.<action>, …
	Action string `json:"action"`
	// Row is the id of the row for an action of a row.
	Row    string            `json:"row,omitempty"`
	Inputs map[string]string `json:"inputs,omitempty"`
	// SkipBackup is the choice of the customer against the backup before the action, see Action.NeedsBackup.
	SkipBackup bool `json:"skipBackup,omitempty"`
}

// ChangesFiles reports whether a step deletes or copies files.
func (a *Action) ChangesFiles() bool {
	return slices.ContainsFunc(a.Run, func(step Step) bool { return len(step.Delete) > 0 || step.Copy != nil })
}

// NeedsBackup reports whether the platform backs up the server before the action. skip is the choice of the customer.
// Nobody chooses for a cron job, so it also backs up before an optional one.
func (a *Action) NeedsBackup(skip bool) bool {
	return !skip && a.Backup != BackupNone && (a.Offline || a.ChangesFiles())
}

// Prepared is a checked call: its values are inserted by Run.
type Prepared struct {
	Action *Action
	// Settings are the settings to write before the steps.
	Settings map[string]string
	values   map[string]string
	types    map[string]string
}

// Prepare checks a call: the action exists and is available, its row exists and its inputs are valid.
func (e *Engine) Prepare(ctx context.Context, call Call, running bool) (*Prepared, error) {
	action, tableRef, ok := e.integration.Action(call.Action)
	if !ok {
		return nil, ErrUnknownAction
	}
	values := e.host.Values()
	if _, ok := e.unavailable(action, values); !ok {
		return nil, ErrUnavailable
	}
	if action.Live && !running {
		return nil, ErrNotRunning
	}
	prepared := &Prepared{Action: action, values: settingValues(values.Settings), types: map[string]string{}}
	for id := range call.Inputs {
		if !slices.ContainsFunc(action.Inputs, func(input Input) bool { return input.ID == id }) {
			return nil, fmt.Errorf("%w: unknown input %s", ErrInvalidInput, id)
		}
	}
	for _, input := range action.Inputs {
		value, err := checkInput(input, call.Inputs[input.ID])
		if err != nil {
			return nil, err
		}
		prepared.values["input."+input.ID] = value
		prepared.types["input."+input.ID] = input.Type
	}
	if tableRef != "" {
		if err := e.prepareRow(ctx, prepared, tableRef, call.Row, values, running); err != nil {
			return nil, err
		}
	}
	for key, template := range action.Settings {
		value, err := expand(template, prepared.values, escapeLine)
		if err != nil {
			return nil, err
		}
		if prepared.Settings == nil {
			prepared.Settings = map[string]string{}
		}
		prepared.Settings[key] = value
	}
	for _, step := range action.Run {
		// Before anything changes, so that the customer can choose another name.
		if step.Copy != nil && step.Copy.New {
			if _, _, err := e.copyPaths(*step.Copy, prepared.values); err != nil {
				return nil, err
			}
		}
	}
	return prepared, nil
}

// copyPaths returns the paths of a copy.
func (e *Engine) copyPaths(step CopyStep, values map[string]string) (from string, to string, err error) {
	if from, err = expand(step.From, values, escapePath); err != nil {
		return "", "", err
	}
	if to, err = expand(step.To, values, escapePath); err != nil {
		return "", "", err
	}
	if step.New {
		// Neither the path nor its values can be a pattern.
		entries, err := e.host.Glob(to)
		if err != nil {
			return "", "", err
		}
		if len(entries) > 0 {
			return "", "", ErrExists
		}
	}
	if path.Clean(from) == path.Clean(to) {
		return "", "", ErrInvalidInput
	}
	return from, to, nil
}

// prepareRow takes the values of the row from the game and never from the caller: a user can only act on a row that
// exists. The rows are read again: a number of a player who left can already belong to somebody else.
func (e *Engine) prepareRow(ctx context.Context, prepared *Prepared, ref string, id string, values Values, running bool) error {
	table := e.integration.table(ref)
	docs := documents{}
	for _, from := range table.From {
		read, _, _ := strings.Cut(from, ".")
		if document, err := e.read(ctx, read, values, running, true); err == nil {
			docs[read] = document
			if docs.resolve(Strings{from}) != nil {
				break
			}
		}
	}
	rows, _ := table.rows(docs, values.Settings)
	index := slices.IndexFunc(rows, func(row Row) bool { return row.ID == id })
	if id == "" || index < 0 {
		return ErrUnknownRow
	}
	row := rows[index]
	prepared.values["row.id"], prepared.values["row.name"] = row.ID, row.Name
	for _, column := range table.Columns {
		prepared.values["row."+column.ID] = asText(row.Cells[column.ID])
	}
	return nil
}

// Run runs the steps of a prepared action and returns the answer of the game, if it has one. The caller writes the
// settings, stops the server and makes the backup before.
func (e *Engine) Run(ctx context.Context, prepared *Prepared, running bool) (string, error) {
	answer := ""
	defer e.forget()
	for n, step := range prepared.Action.Run {
		text, err := e.step(ctx, step, prepared, running)
		if err != nil {
			return answer, fmt.Errorf("step %d: %w", n+1, err)
		}
		if text != "" {
			answer = text
		}
	}
	return answer, nil
}

// forget makes the next state read everything again: an action changed the game.
func (e *Engine) forget() {
	e.mu.Lock()
	states := make([]*cachedRead, 0, len(e.reads))
	for _, state := range e.reads {
		states = append(states, state)
	}
	e.mu.Unlock()
	for _, state := range states {
		state.mu.Lock()
		state.at, state.retryAt = time.Time{}, time.Time{}
		state.mu.Unlock()
	}
}

func (e *Engine) step(ctx context.Context, step Step, prepared *Prepared, running bool) (string, error) {
	values := prepared.values
	switch {
	case step.Console != "":
		if step.OnlyRunning && !running {
			return "", nil
		}
		command, err := expand(step.Console, values, escapeCommand)
		if err != nil {
			return "", err
		}
		return "", e.host.SendCommand(ctx, strings.TrimSpace(command))
	case step.ConsoleCheck != nil:
		return e.consoleCheck(ctx, *step.ConsoleCheck, values)
	case step.HTTP != nil:
		_, err := e.request(ctx, *step.HTTP, e.host.Values(), values, prepared.types)
		return "", err
	case step.Rcon != nil:
		command, err := expand(step.Rcon.Command, values, escapeCommand)
		if err != nil {
			return "", err
		}
		answer, err := e.rcon(ctx, step.Rcon.Source, strings.TrimSpace(command), e.host.Values())
		return clamp(answer), err
	case step.ListFile != nil:
		return "", e.listFile(*step.ListFile, values)
	case step.JSONList != nil:
		return "", e.jsonList(*step.JSONList, values, prepared.types)
	case len(step.Delete) > 0:
		for _, template := range step.Delete {
			pattern, err := expand(template, values, escapePath)
			if err != nil {
				return "", err
			}
			entries, err := e.host.Glob(pattern)
			if err != nil {
				return "", err
			}
			for _, entry := range entries {
				if err := e.host.Remove(entry.Path); err != nil {
					return "", err
				}
			}
		}
		return "", nil
	case step.Copy != nil:
		from, to, err := e.copyPaths(*step.Copy, values)
		if err != nil {
			return "", err
		}
		return "", e.host.Copy(from, to)
	case step.Wait > 0:
		select {
		case <-time.After(time.Duration(step.Wait) * time.Second):
			return "", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "", nil
}

func (e *Engine) consoleCheck(ctx context.Context, check ConsoleCheck, values map[string]string) (string, error) {
	command, err := expand(check.Command, values, escapeCommand)
	if err != nil {
		return "", err
	}
	compile := func(pattern string) *regexp.Regexp {
		if pattern == "" {
			return nil
		}
		return regexp.MustCompile(pattern)
	}
	success, failure := compile(check.Success), compile(check.Failure)
	line, refused := "", false
	command = strings.TrimSpace(command)
	_, err = e.command(ctx, command, nil, nil, func(l string) bool {
		// Games repeat the command, some with a text around it. It is no answer.
		if strings.Contains(l, command) {
			return false
		}
		if failure != nil && failure.MatchString(l) {
			line, refused = l, true
			if n := failure.SubexpIndex("message"); n > 0 {
				line = failure.FindStringSubmatch(l)[n]
			}
		} else if success != nil && success.MatchString(l) {
			line = l
		}
		return line != "" || refused
	}, checkTimeout)
	if err != nil {
		return "", err
	}
	if refused {
		return "", &ActionError{Message: clamp(line)}
	}
	if line == "" && success != nil {
		return "", errNoAnswer
	}
	return clamp(line), nil
}

// listFile changes one entry and leaves every other line, comments and the order as they are.
func (e *Engine) listFile(step ListFileStep, values map[string]string) error {
	name, err := expand(step.Path, values, escapePath)
	if err != nil {
		return err
	}
	content, err := e.readExisting(name)
	if err != nil {
		return err
	}
	entry, err := expand(step.Add+step.Remove, values, escapeLine)
	if err != nil {
		return err
	}
	entry = strings.TrimSpace(entry)
	if entry == "" || step.Comment != "" && strings.Contains(entry, step.Comment) {
		return ErrInvalidInput
	}
	newline := "\n"
	if strings.Contains(content, "\r\n") {
		newline = "\r\n"
	}
	var lines []string
	if content != "" {
		lines = strings.Split(strings.TrimSuffix(content, newline), newline)
	}
	from, to := sectionLines(lines, step.Section)
	same := func(line string) bool { return lineEntry(line, step.Comment, step.Prefix) == entry }
	at := slices.IndexFunc(lines[from:to], same)
	if step.Remove != "" {
		if at < 0 {
			return ErrUnknownRow
		}
		kept := slices.DeleteFunc(slices.Clone(lines[from:to]), same)
		lines = slices.Concat(lines[:from], kept, lines[to:])
	} else {
		if at >= 0 {
			return nil
		}
		if step.Section != "" && !slices.ContainsFunc(lines, func(line string) bool { return strings.TrimSpace(line) == "["+step.Section+"]" }) {
			lines = append(lines, "["+step.Section+"]")
			to = len(lines)
		}
		// Blank lines at the end of a section stay between it and the next one.
		for step.Section != "" && to > from && strings.TrimSpace(lines[to-1]) == "" {
			to--
		}
		lines = slices.Insert(lines, to, step.Prefix+entry)
	}
	result := ""
	if len(lines) > 0 {
		result = strings.Join(lines, newline) + newline
	}
	return e.host.WriteFile(name, []byte(result))
}

// readExisting returns the content of a file, "" when it does not exist.
func (e *Engine) readExisting(name string) (string, error) {
	entries, err := e.host.Glob(name)
	if err != nil || len(entries) == 0 {
		return "", err
	}
	if entries[0].Dir || entries[0].Size > maxReadSize {
		return "", fmt.Errorf("%s cannot be edited", name)
	}
	content, _, err := e.host.ReadFile(name, maxReadSize)
	return string(content), err
}

func (e *Engine) jsonList(step JSONListStep, values map[string]string, types map[string]string) error {
	name, err := expand(step.Path, values, escapePath)
	if err != nil {
		return err
	}
	content, err := e.readExisting(name)
	if err != nil {
		return err
	}
	var change func(list []any) ([]any, error)
	if step.Remove != "" {
		id, err := expand(step.Remove, values, nil)
		if err != nil {
			return err
		}
		change = func(list []any) ([]any, error) {
			kept := slices.DeleteFunc(slices.Clone(list), func(entry any) bool { return asText(lookup(entry, step.Key)) == id })
			if len(kept) == len(list) {
				return nil, ErrUnknownRow
			}
			return kept, nil
		}
	} else {
		add, err := expandJSON(step.Add, values, types)
		if err != nil {
			return err
		}
		change = func(list []any) ([]any, error) {
			if step.Key != "" || isScalar(add) {
				id := asText(lookup(add, step.Key))
				list = slices.DeleteFunc(slices.Clone(list), func(entry any) bool { return asText(lookup(entry, step.Key)) == id })
			}
			return append(list, add), nil
		}
	}
	result, err := changeJSONList(content, step.At, change)
	if err != nil {
		return err
	}
	return e.host.WriteFile(name, result)
}

func isScalar(value any) bool {
	switch value.(type) {
	case map[string]any, []any, nil:
		return false
	}
	return true
}

// request sends an HTTP request of a read or an action.
func (e *Engine) request(ctx context.Context, request HTTPRead, values Values, insert map[string]string, types map[string]string) ([]byte, error) {
	path, err := expand(request.Path, insert, escapeURL)
	if err != nil {
		return nil, err
	}
	var body []byte
	if request.Body != nil {
		document, err := expandJSON(request.Body, insert, types)
		if err != nil {
			return nil, err
		}
		if body, err = json.Marshal(document); err != nil {
			return nil, err
		}
	}
	source := e.integration.Sources[request.Source]
	return e.do(ctx, request.Source, source, request.Method, path, body, values, true)
}

func containerPort(source Source, ports map[string]cartridge.PortInfo) (int, error) {
	if source.ContainerPort > 0 {
		return source.ContainerPort, nil
	}
	port, ok := ports[source.Port]
	if !ok || port.Container <= 0 {
		return 0, fmt.Errorf("the port %s is not allocated", source.Port)
	}
	return port.Container, nil
}
