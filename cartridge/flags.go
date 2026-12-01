package cartridge

//go:generate go run ./internal/gen

import (
	"encoding/json"
	"regexp"
)

// PanelFlags are the panel flags of a definition after derivation and overrides.
type PanelFlags struct {
	Installable     bool `json:"installable"`
	ShowMap         bool `json:"showMap"`
	ShowPlayerCount bool `json:"showPlayerCount"`
	SteamConnect    bool `json:"steamConnect"`
	ConsoleCommands bool `json:"consoleCommands"`
}

// EffectiveFlags derives the panel flags (SPEC §13.2) and applies the overrides of d.Flags.
// Installable is always derived.
func EffectiveFlags(d *Definition) PanelFlags {
	q := d.Query
	flags := PanelFlags{
		Installable: len(d.Install) > 0,
		ShowMap: q.Protocol == QueryA2S ||
			(q.Protocol == QueryRcon && hasNamedGroup(q.Pattern, "map")) ||
			(q.Protocol == QueryHTTP && q.Paths != nil && q.Paths.Map != ""),
		ShowPlayerCount: (q.Protocol != "" && q.Protocol != QueryNone) ||
			(d.Players != nil && (d.Players.JoinPattern != "" || d.Players.LeavePattern != "")),
		SteamConnect:    d.SteamAppID != 0 && q.Protocol == QueryA2S,
		ConsoleCommands: d.Run.Console.Via != ConsoleNone,
	}
	override := func(target *bool, value *bool) {
		if value != nil {
			*target = *value
		}
	}
	override(&flags.ShowMap, d.Flags.ShowMap)
	override(&flags.ShowPlayerCount, d.Flags.ShowPlayerCount)
	override(&flags.SteamConnect, d.Flags.SteamConnect)
	override(&flags.ConsoleCommands, d.Flags.ConsoleCommands)
	return flags
}

func hasNamedGroup(pattern string, name string) bool {
	re, err := regexp.Compile(pattern)
	if err != nil || pattern == "" {
		return false
	}
	return re.SubexpIndex(name) >= 0
}

// marshalGenerated encodes a generated JSON file (indented, trailing newline).
func marshalGenerated(value any) []byte {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}
