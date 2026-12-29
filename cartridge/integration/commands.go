package integration

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// maxCommands limits the commands of a server: large Garry's Mod servers have a few hundred.
	maxCommands = 1500
	// maxCommandText limits the arguments and the help of a command.
	maxCommandText = 160
)

// commandName is what the panel offers as a command: up to three words, so that subcommands work (ulx kick). The names
// come from addons, and whoever sends one should see what it does: no quotes, semicolons or other separators.
var commandName = regexp.MustCompile(`^[A-Za-z0-9_+!][A-Za-z0-9_.:+-]{0,63}(?: [A-Za-z0-9_.:+-]{1,64}){0,2}$`)

// Command is a console command of a running server.
type Command struct {
	Name string `json:"name"`
	Args string `json:"args,omitempty"`
	Help string `json:"help,omitempty"`
}

// Commands returns the console commands of the running server by name, nil when the game has none or did not say.
func (e *Engine) Commands(ctx context.Context, running bool) []Command {
	commands := e.integration.Commands
	if commands == nil || !running {
		return nil
	}
	needed := map[string]bool{}
	for _, ref := range commands.From {
		id, _, _ := strings.Cut(ref, ".")
		needed[id] = true
	}
	docs, _ := e.readAll(ctx, needed, e.host.Values(), running)
	list, _ := docs.resolve(commands.From).([]any)
	var found []Command
	for _, entry := range list {
		command := Command{Name: asText(entry)}
		if fields, ok := entry.(map[string]any); ok {
			command = Command{Name: asText(fields["name"]), Args: commandText(fields["args"]), Help: commandText(fields["help"])}
		}
		if commandName.MatchString(command.Name) {
			found = append(found, command)
		}
	}
	slices.SortStableFunc(found, func(a, b Command) int { return cmp.Compare(a.Name, b.Name) })
	found = slices.CompactFunc(found, func(a, b Command) bool { return a.Name == b.Name })
	return found[:min(len(found), maxCommands)]
}

// commandText returns a text of a command without line breaks and not too long.
func commandText(value any) string {
	text := asText(value)
	if utf8.RuneCountInString(text) > maxCommandText {
		text = strings.TrimSpace(string([]rune(text)[:maxCommandText-1])) + "…"
	}
	return text
}
