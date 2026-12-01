// Package readme generates the README of every game image (also its Docker Hub
// description) and the game list of the repository README from the definitions.
package readme

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/ips-hosting/game-images/cartridge"
)

// usesTemplate reports whether a template of the definition contains the text (e.g. ".Server.IPv4").
func usesTemplate(data string, needle string) bool {
	return strings.Contains(data, needle)
}

// exampleSettings returns the settings of the quick start (the required ones without a default, else the first
// string setting, plus settings that an error precondition requires) and their example values.
func exampleSettings(d *cartridge.Definition) ([]cartridge.Setting, func(cartridge.Setting) string) {
	resolved := cartridge.ResolveSettings(d, cartridge.Values{})
	var example []cartridge.Setting
	for _, setting := range d.Settings {
		if setting.Validation != nil && setting.Validation.Required && resolved[setting.Key] == "" {
			example = append(example, setting)
		}
	}
	if len(example) == 0 {
		for _, setting := range d.Settings {
			if setting.Type == cartridge.SettingString && (d.Run.ImageVariants == nil || setting.Key != d.Run.ImageVariants.Setting) && len(example) < 1 {
				example = append(example, setting)
			}
		}
	}
	// Settings that an error precondition requires to be true (e.g. EULA=1) belong into the example, too.
	forced := map[string]string{}
	for _, precondition := range d.Preconditions {
		if check := precondition.Check; precondition.Severity == "error" && check.Setting != "" && check.Truthy != nil && *check.Truthy && !cartridge.Truthy(resolved[check.Setting]) {
			if setting := d.Setting(check.Setting); setting != nil {
				forced[setting.Key] = "1"
				example = append(example, *setting)
			}
		}
	}
	return example, func(setting cartridge.Setting) string {
		if value, ok := forced[setting.Key]; ok {
			return value
		}
		if value := resolved[setting.Key]; value != "" && !strings.ContainsAny(value, "\n\"'$`\\") {
			return value
		}
		return "..."
	}
}

// RunCommand returns the run command of the quick start for a container runtime (docker or podman) and an image:
// ports, the data volume, the settings a user has to set, credentials and the stop timeout. Lines end with " \".
func RunCommand(d *cartridge.Definition, engine string, image string) string {
	var b strings.Builder
	example, exampleValue := exampleSettings(d)
	b.WriteString(engine + " run -d -it --name " + d.Short + " \\\n")
	for _, port := range d.Ports {
		fmt.Fprintf(&b, "  -p %d:%d/%s \\\n", port.Default, port.Default, strings.ToLower(port.Protocol))
	}
	fmt.Fprintf(&b, "  -v %s-data:%s \\\n", d.Short, d.Run.DataPath)
	for _, setting := range example {
		fmt.Fprintf(&b, "  -e %s=\"%s\" \\\n", cartridge.EnvName(setting.Key), exampleValue(setting))
	}
	if hostLogin(d) {
		b.WriteString("  -e STEAM_USERNAME=... -e STEAM_PASSWORD=... \\\n")
	}
	if slices.ContainsFunc(d.Mods, func(m cartridge.Mods) bool { return m.Provider == cartridge.ModProviderCurseForge }) {
		b.WriteString("  -e CURSEFORGE_API_KEY=... \\\n")
	}
	fmt.Fprintf(&b, "  --stop-timeout %d \\\n  %s\n", d.Run.Stop.TimeoutSeconds+5, image)
	return b.String()
}

//go:embed game.md.tmpl
var gameTemplateText string

var gameTemplate = template.Must(template.New("game.md.tmpl").Parse(gameTemplateText))

// gameData is the data of game.md.tmpl.
type gameData struct {
	Name, Description, Short, Image, DataPath string
	// RunCommand is the docker run command of the quick start.
	RunCommand string
	// StopCommand and StopSignal say how the image stops the server when it is not a plain SIGTERM.
	StopCommand, StopSignal string
	StopTimeout             int
	Ports                   []portData
	Example                 []exampleData
	// VariantEnv and Variants are set for images with one tag per variant.
	VariantEnv     string
	Variants       []variantData
	Settings       []settingData
	CurseForgeMods []modsData
	WorkshopMods   []modsData

	Steamcmd, Installs, HostLogin, CurseForge bool
	MachineID, UsesRAM, UsesIPv4, Generates   bool
	// Preconditions are the messages of the error preconditions.
	Preconditions []string
	Requirements  string
}

type portData struct {
	Default int
	// Protocol is lower case (docker), ProtocolName as declared.
	Protocol, ProtocolName, Env, Label string
	// Other is the port of the "another port" example.
	Other int
}

type exampleData struct{ Env, Value string }

type variantData struct{ Tags, Variant string }

type settingData struct{ Env, Default, Info string }

// modsData is a mods declaration: Env are its setting variables, joined for a sentence.
type modsData struct{ Env, Dir string }

// modsEnv joins the variables of the settings of a mods declaration ("A` and `B", for use inside backticks).
func modsEnv(mods cartridge.Mods) string {
	names := make([]string, len(mods.Settings))
	for i, key := range mods.Settings {
		names[i] = cartridge.EnvName(key)
	}
	return strings.Join(names, "` and `")
}

// hostLogin reports whether steamcmd needs a Steam account (an install stage or the Steam Workshop).
func hostLogin(d *cartridge.Definition) bool {
	return slices.ContainsFunc(d.Install, func(s cartridge.InstallStage) bool { return s.Login == cartridge.LoginHost }) ||
		slices.ContainsFunc(d.Mods, func(m cartridge.Mods) bool {
			return m.SteamWorkshop != nil && m.SteamWorkshop.Login == cartridge.LoginHost
		})
}

// Game renders the README of a game image (game.md.tmpl).
func Game(d *cartridge.Definition) []byte {
	resolved := cartridge.ResolveSettings(d, cartridge.Values{})
	definitionJSON := string(mustJSON(d))
	image := cartridge.ImageRepository + d.Short
	data := gameData{
		Name:        d.Name.Text("en"),
		Short:       d.Short,
		Image:       image,
		DataPath:    d.Run.DataPath,
		RunCommand:  RunCommand(d, "docker", image),
		StopTimeout: d.Run.Stop.TimeoutSeconds + 5,
		Steamcmd:    slices.ContainsFunc(d.Install, func(s cartridge.InstallStage) bool { return s.Kind == cartridge.StageSteamcmd }),
		Installs:    len(d.Install) > 0,
		HostLogin:   hostLogin(d),
		CurseForge:  slices.ContainsFunc(d.Mods, func(m cartridge.Mods) bool { return m.Provider == cartridge.ModProviderCurseForge }),
		MachineID:   d.Run.MachineID,
		UsesRAM:     usesTemplate(definitionJSON, ".Server.RamMB"),
		UsesIPv4:    usesTemplate(definitionJSON, ".Server.IPv4"),
		Generates:   slices.ContainsFunc(d.Settings, func(s cartridge.Setting) bool { return s.Generate != nil }),
	}
	if d.Description != nil {
		data.Description = strings.TrimSpace(d.Description.Text("en"))
	}
	if d.Run.Stop.Via == cartridge.StopCommand {
		data.StopCommand = strings.Join(d.Run.Stop.Commands, "`, then `")
	} else if d.Run.Stop.Signal != "SIGTERM" {
		data.StopSignal = d.Run.Stop.Signal
	}
	for _, port := range d.Ports {
		label := port.Identifier
		if port.Name != nil {
			label = cell(port.Name.Text("en"))
		}
		data.Ports = append(data.Ports, portData{
			Default: port.Default, Protocol: strings.ToLower(port.Protocol), ProtocolName: port.Protocol,
			Env: cartridge.PortEnvName(port.Identifier), Label: label, Other: port.Default + 100,
		})
	}
	example, exampleValue := exampleSettings(d)
	for _, setting := range example {
		data.Example = append(data.Example, exampleData{Env: cartridge.EnvName(setting.Key), Value: exampleValue(setting)})
	}
	if targets := cartridge.BuildTargets(d); len(targets) > 1 {
		data.VariantEnv = cartridge.EnvName(d.Run.ImageVariants.Setting)
		for _, target := range targets {
			tags := "`" + target.Tag + "`"
			if target.Default {
				tags += ", `latest`"
			}
			data.Variants = append(data.Variants, variantData{Tags: tags, Variant: target.Variant})
		}
	}
	for _, setting := range d.Settings {
		if d.Run.ImageVariants != nil && setting.Key == d.Run.ImageVariants.Setting {
			continue
		}
		data.Settings = append(data.Settings, settingData{
			Env: cartridge.EnvName(setting.Key), Default: settingDefault(setting, resolved[setting.Key]), Info: settingInfo(setting),
		})
	}
	for _, mods := range d.Mods {
		entry := modsData{Env: modsEnv(mods), Dir: mods.Dir}
		switch mods.Provider {
		case cartridge.ModProviderCurseForge:
			data.CurseForgeMods = append(data.CurseForgeMods, entry)
		case cartridge.ModProviderSteamWorkshop:
			data.WorkshopMods = append(data.WorkshopMods, entry)
		}
	}
	for _, precondition := range d.Preconditions {
		if precondition.Severity == "error" {
			data.Preconditions = append(data.Preconditions, strings.TrimSpace(precondition.Message.Text("en")))
		}
	}
	if r := d.Requirements; r.MinRAM > 0 || r.MinCPUThreads > 0 {
		data.Requirements = requirements(r)
	}

	var b bytes.Buffer
	if err := gameTemplate.Execute(&b, data); err != nil {
		// The template and its data are fixed at build time; an error is a bug that the catalog test catches.
		panic(err)
	}
	return b.Bytes()
}

func settingDefault(setting cartridge.Setting, value string) string {
	switch {
	case setting.Generate != nil && value == "":
		return "*generated*"
	case setting.Validation != nil && setting.Validation.Required && value == "":
		return "**required**"
	case setting.Type == cartridge.SettingHiddenString && value != "":
		return "*set*"
	case value == "":
		return ""
	}
	return "`" + cell(value) + "`"
}

func settingInfo(setting cartridge.Setting) string {
	info := cell(setting.Name.Text("en"))
	var values []string
	for _, value := range setting.Values {
		values = append(values, "`"+cell(value.Value)+"`")
	}
	switch {
	case len(values) > 0 && len(values) <= 12:
		info += ": " + strings.Join(values, ", ")
	case setting.Type == cartridge.SettingBoolean:
		info += ": `1` or `0`"
	case setting.Type == cartridge.SettingStringList:
		info += ` (JSON list, e.g. ["a","b"])`
	}
	if v := setting.Validation; v != nil && (v.Min != nil || v.Max != nil) {
		info += fmt.Sprintf(" (%s–%s)", formatBound(v.Min), formatBound(v.Max))
	}
	return info
}

func formatBound(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

func requirements(r cartridge.Requirements) string {
	var parts []string
	if r.MinRAM > 0 {
		parts = append(parts, fmt.Sprintf("%d MB RAM", r.MinRAM))
	}
	if r.MinCPUThreads > 0 {
		parts = append(parts, strconv.FormatFloat(r.MinCPUThreads, 'f', -1, 64)+" CPU thread(s)")
	}
	if r.MinDiskspace > 0 {
		parts = append(parts, fmt.Sprintf("%d GB disk space", r.MinDiskspace))
	}
	return strings.Join(parts, ", ")
}

// cell escapes a value for a Markdown table cell.
func cell(value string) string {
	value = strings.ReplaceAll(value, "|", "\\|")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

// Markers of the generated game list in the README of the repository.
const (
	gameListStart = "<!-- games:start (generated by `cartridge catalog generate`) -->\n"
	gameListEnd   = "<!-- games:end -->"
)

// List replaces the game list between the markers of the repository README.
func List(readme []byte, definitions []*cartridge.Definition) ([]byte, error) {
	text := string(readme)
	start := strings.Index(text, gameListStart)
	end := strings.Index(text, gameListEnd)
	if start < 0 || end < start {
		return nil, errors.New("README.md has no game list markers")
	}
	var list strings.Builder
	list.WriteString("| Game | Image |\n|---|---|\n")
	for _, d := range definitions {
		fmt.Fprintf(&list, "| [%s](games/%s/README.md) | `%s%s` |\n", cell(d.Name.Text("en")), d.Short, cartridge.ImageRepository, d.Short)
	}
	return []byte(text[:start+len(gameListStart)] + list.String() + text[end:]), nil
}
