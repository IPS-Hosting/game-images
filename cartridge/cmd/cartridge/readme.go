package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
)

// readme writes games/<short>/README.md of every definition (also the Docker Hub description of ipshosting/<short>).
// With -check it fails instead when a README is not current (CI).
func readme(args []string) error {
	flags := flag.NewFlagSet("readme", flag.ExitOnError)
	root := flags.String("root", ".", "repository root containing games/")
	check := flags.Bool("check", false, "fail when a README is not current instead of writing it")
	_ = flags.Parse(args)

	files, err := catalog(*root)
	if err != nil {
		return err
	}
	stale := 0
	update := func(target string, content []byte) error {
		existing, err := os.ReadFile(target)
		if err == nil && bytes.Equal(existing, content) {
			return nil
		}
		if *check {
			rel, _ := filepath.Rel(*root, target)
			fmt.Printf("::error file=%s::not current, run: go run ./cmd/cartridge readme -root ..\n", rel)
			stale++
			return nil
		}
		return os.WriteFile(target, content, 0o644)
	}
	var definitions []*cartridge.Definition
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		d, err := cartridge.Parse(data)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		definitions = append(definitions, d)
		if err := update(filepath.Join(filepath.Dir(file), "README.md"), gameReadme(d)); err != nil {
			return err
		}
	}
	rootReadme := filepath.Join(*root, "README.md")
	existing, err := os.ReadFile(rootReadme)
	if err != nil {
		return err
	}
	content, err := gameList(existing, definitions)
	if err != nil {
		return err
	}
	if err := update(rootReadme, content); err != nil {
		return err
	}
	if stale > 0 {
		return fmt.Errorf("%d README(s) not current", stale)
	}
	return nil
}

// usesTemplate reports whether a template of the definition contains the text (e.g. ".Server.IPv4").
func usesTemplate(data string, needle string) bool {
	return strings.Contains(data, needle)
}

// gameReadme renders the README of a standalone image.
func gameReadme(d *cartridge.Definition) []byte {
	var b strings.Builder
	name := d.Name.Text("en")
	image := cartridge.StandaloneRepository + d.Short
	targets := cartridge.BuildTargets(d)
	resolved := cartridge.ResolveSettings(d, cartridge.Values{})
	definitionJSON := string(mustJSON(d))
	steamcmd := slices.ContainsFunc(d.Install, func(s cartridge.InstallStage) bool { return s.Kind == cartridge.StageSteamcmd })
	hostLogin := slices.ContainsFunc(d.Install, func(s cartridge.InstallStage) bool { return s.Login == cartridge.LoginHost })
	stopTimeout := d.Run.Stop.TimeoutSeconds + 5
	curseForge := slices.ContainsFunc(d.Mods, func(m cartridge.Mods) bool { return m.Provider == cartridge.ModProviderCurseForge })

	fmt.Fprintf(&b, "<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->\n# %s dedicated server\n\n", name)
	if d.Description != nil {
		fmt.Fprintf(&b, "%s\n\n", strings.TrimSpace(d.Description.Text("en")))
	}
	fmt.Fprintf(&b, "Docker image `%s`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/%s/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.\n\n", image, d.Short)

	// Quick start: ports, volume and the settings a user has to set (required ones, else the first two).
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
	exampleValue := func(setting cartridge.Setting) string {
		if value, ok := forced[setting.Key]; ok {
			return value
		}
		if value := resolved[setting.Key]; value != "" && !strings.ContainsAny(value, "\n\"'$`\\") {
			return value
		}
		return "..."
	}

	b.WriteString("## Quick start\n\n```sh\ndocker run -d -it --name " + d.Short + " \\\n")
	for _, port := range d.Ports {
		fmt.Fprintf(&b, "  -p %d:%d/%s \\\n", port.Default, port.Default, strings.ToLower(port.Protocol))
	}
	fmt.Fprintf(&b, "  -v %s-data:%s \\\n", d.Short, d.Run.DataPath)
	for _, setting := range example {
		fmt.Fprintf(&b, "  -e %s=\"%s\" \\\n", cartridge.EnvName(setting.Key), exampleValue(setting))
	}
	if hostLogin {
		b.WriteString("  -e STEAM_USERNAME=... -e STEAM_PASSWORD=... \\\n")
	}
	if curseForge {
		b.WriteString("  -e CURSEFORGE_API_KEY=... \\\n")
	}
	fmt.Fprintf(&b, "  --stop-timeout %d \\\n  %s\n```\n\n", stopTimeout, image)

	b.WriteString("`docker stop` stops the server gracefully")
	if d.Run.Stop.Via == cartridge.StopCommand {
		fmt.Fprintf(&b, " (the image sends `%s` to the server console)", d.Run.Stop.Command)
	} else if d.Run.Stop.Signal != "" && d.Run.Stop.Signal != "SIGTERM" {
		fmt.Fprintf(&b, " (the image sends %s to the server)", d.Run.Stop.Signal)
	}
	b.WriteString(". Follow the log with `docker logs -f " + d.Short + "`; `docker attach " + d.Short + "` opens the server console (detach with Ctrl+P Ctrl+Q).\n\n")

	b.WriteString("## Docker Compose\n\n```yaml\nservices:\n  " + d.Short + ":\n    image: " + image + "\n    restart: unless-stopped\n")
	fmt.Fprintf(&b, "    stop_grace_period: %ds\n    stdin_open: true\n    tty: true\n", stopTimeout)
	if len(d.Ports) > 0 {
		b.WriteString("    ports:\n")
		for _, port := range d.Ports {
			fmt.Fprintf(&b, "      - \"%d:%d/%s\"\n", port.Default, port.Default, strings.ToLower(port.Protocol))
		}
	}
	fmt.Fprintf(&b, "    volumes:\n      - data:%s\n", d.Run.DataPath)
	if len(example) > 0 || hostLogin || curseForge {
		b.WriteString("    environment:\n")
		for _, setting := range example {
			fmt.Fprintf(&b, "      %s: \"%s\"\n", cartridge.EnvName(setting.Key), exampleValue(setting))
		}
		if hostLogin {
			b.WriteString("      STEAM_USERNAME: \"...\"\n      STEAM_PASSWORD: \"...\"\n")
		}
		if curseForge {
			b.WriteString("      CURSEFORGE_API_KEY: \"...\"\n")
		}
	}
	b.WriteString("volumes:\n  data:\n```\n\n")

	if len(targets) > 1 {
		setting := d.Run.ImageVariants.Setting
		fmt.Fprintf(&b, "## Tags\n\nOne image per %s:\n\n| Tag | %s |\n|---|---|\n", cartridge.EnvName(setting), cartridge.EnvName(setting))
		for _, target := range targets {
			tag := "`" + target.Tag + "`"
			if target.Default {
				tag += ", `latest`"
			}
			fmt.Fprintf(&b, "| %s | %s |\n", tag, target.Variant)
		}
		b.WriteString("\n")
	}
	b.WriteString("Every build also gets a date tag (`YYYY.MM.DD`")
	if len(targets) > 1 {
		b.WriteString(", `<tag>-YYYY.MM.DD`")
	}
	b.WriteString(") that never changes; pin it to update on your own schedule.\n\n")

	if len(d.Settings) > 0 {
		b.WriteString("## Settings\n\n| Variable | Default | Setting |\n|---|---|---|\n")
		for _, setting := range d.Settings {
			if d.Run.ImageVariants != nil && setting.Key == d.Run.ImageVariants.Setting {
				continue
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n", cartridge.EnvName(setting.Key), settingDefault(setting, resolved[setting.Key]), settingInfo(setting))
		}
		b.WriteString("\n")
	}

	if len(d.Ports) > 0 {
		b.WriteString("## Ports\n\n| Port | Protocol | Variable | Port |\n|---|---|---|---|\n")
		for _, port := range d.Ports {
			label := port.Identifier
			if port.Name != nil {
				label = cell(port.Name.Text("en"))
			}
			fmt.Fprintf(&b, "| %d | %s | `%s` | %s |\n", port.Default, port.Protocol, cartridge.PortEnvName(port.Identifier), label)
		}
		b.WriteString("\nTo use another port, set its variable and publish the same port (`-e " + cartridge.PortEnvName(d.Ports[0].Identifier) + "=" + strconv.Itoa(d.Ports[0].Default+100) + " -p " + strconv.Itoa(d.Ports[0].Default+100) + ":" + strconv.Itoa(d.Ports[0].Default+100) + "/" + strings.ToLower(d.Ports[0].Protocol) + "`).\n\n")
	}

	b.WriteString("## Good to know\n\n")
	if steamcmd {
		b.WriteString("- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.\n")
	} else if len(d.Install) > 0 {
		b.WriteString("- The game is installed on the first start and again after an update of the image. `CARTRIDGE_UPDATE=true` reinstalls it on every start.\n")
	}
	if hostLogin {
		b.WriteString("- The dedicated server needs a Steam login: `STEAM_USERNAME` and `STEAM_PASSWORD` of an account that owns the game and does not ask for a Steam Guard code. They are only used for steamcmd and never reach the game server.\n")
	}
	for _, mods := range d.Mods {
		if mods.Provider != cartridge.ModProviderCurseForge {
			continue
		}
		fmt.Fprintf(&b, "- Mods from CurseForge: list the mod ids in `%s` (JSON array, e.g. `[\"123456\", \"234567:5012345\"]`); `<modId>:<fileId>` pins a file, otherwise every start installs the newest version together with its required dependencies into `%s/`. This needs your own CurseForge API key in `CURSEFORGE_API_KEY` (create one at https://console.curseforge.com; without it the mods are skipped with a warning); the key never reaches the game server. Your own files in `%s/` are kept.\n", cartridge.EnvName(mods.Setting), mods.Dir, mods.Dir)
	}
	if d.Run.MachineID {
		b.WriteString("- The server binds its login to the machine id: mount a fixed one, e.g. `-v ./machine-id:/etc/machine-id:ro` (create it once with `uuidgen | tr -d - > machine-id`).\n")
	}
	if usesTemplate(definitionJSON, ".Server.RamMB") {
		b.WriteString("- The server sizes its memory from the memory limit of the container: set one (`--memory 4g`, compose `mem_limit`), else it plans with the memory of the whole host.\n")
	}
	if usesTemplate(definitionJSON, ".Server.IPv4") {
		b.WriteString("- Set `CARTRIDGE_PUBLIC_IP` to the public IPv4 address of the host: the server announces it to players and server lists.\n")
	}
	for _, setting := range d.Settings {
		if setting.Generate != nil {
			b.WriteString("- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `" + d.Run.DataPath + "/.cartridge/generated-settings.json`.\n")
			break
		}
	}
	for _, precondition := range d.Preconditions {
		if precondition.Severity == "error" {
			b.WriteString("- " + strings.TrimSpace(precondition.Message.Text("en")) + "\n")
		}
	}
	b.WriteString("- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.\n")
	if r := d.Requirements; r.MinRAM > 0 || r.MinCPUThreads > 0 {
		fmt.Fprintf(&b, "- Needs at least %s.\n", requirements(r))
	}
	b.WriteString("\n## Hosted\n\nNo server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.\n")
	b.WriteString("\n" + legalNotice(name, steamcmd))
	return []byte(b.String())
}

// legalNotice is the disclaimer of every game README (also the Docker Hub description): no
// affiliation, trademarks of their owners, no game files in the image, the user's own license.
func legalNotice(name string, steamcmd bool) string {
	thirdParty := "Third-party software in the image and its base image"
	if steamcmd {
		thirdParty = "Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image"
	}
	return "## Legal notice\n\n" +
		"This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of " + name + ". " +
		name + " and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.\n\n" +
		"The image does not contain " + name + " or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. " +
		thirdParty + " are subject to their own licenses.\n\n" +
		"You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. " +
		"The image grants no rights to the game. The tooling is provided \"as is\", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).\n"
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
	gameListStart = "<!-- games:start (generated by `cartridge readme`) -->\n"
	gameListEnd   = "<!-- games:end -->"
)

// gameList replaces the game list between the markers of the repository README.
func gameList(readme []byte, definitions []*cartridge.Definition) ([]byte, error) {
	text := string(readme)
	start := strings.Index(text, gameListStart)
	end := strings.Index(text, gameListEnd)
	if start < 0 || end < start {
		return nil, errors.New("README.md has no game list markers")
	}
	var list strings.Builder
	list.WriteString("| Game | Image |\n|---|---|\n")
	for _, d := range definitions {
		fmt.Fprintf(&list, "| [%s](games/%s/README.md) | `%s%s` |\n", cell(d.Name.Text("en")), d.Short, cartridge.StandaloneRepository, d.Short)
	}
	return []byte(text[:start+len(gameListStart)] + list.String() + text[end:]), nil
}
