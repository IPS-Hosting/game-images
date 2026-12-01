package importer

import (
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

const digest = "@sha256:1111111111111111111111111111111111111111111111111111111111111111"

// steamcmdEgg is shaped like the eggs of pelican-eggs/games-steamcmd (config as JSON strings, PTDL_v2).
const steamcmdEgg = `{
  "meta": {"version": "PTDL_v2"},
  "name": "Demo Survival",
  "description": "A demo survival game.\n\nSecond paragraph.",
  "docker_images": {"ghcr.io/parkervcp/yolks:debian": "ghcr.io/parkervcp/yolks:debian` + digest + `"},
  "startup": "./DemoServer -port {{SERVER_PORT}} -name \"{{SERVER_NAME}}\" -players {{MAX_PLAYERS}}",
  "config": {
    "files": "{\"server.properties\": {\"parser\": \"properties\", \"find\": {\"server-port\": \"{{server.build.default.port}}\", \"motd\": \"{{server.build.env.SERVER_NAME}}\"}}}",
    "startup": "{\"done\": \"Server started\"}",
    "logs": "{}",
    "stop": "quit"
  },
  "scripts": {"installation": {"script": "#!/bin/bash\n./steamcmd.sh +force_install_dir /mnt/server +login anonymous +app_update ${SRCDS_APPID} validate +quit\n", "container": "ghcr.io/parkervcp/installers:debian", "entrypoint": "bash"}},
  "variables": [
    {"name": "Server Name", "description": "Shown in the server list.", "env_variable": "SERVER_NAME", "default_value": "My Server", "user_viewable": true, "user_editable": true, "rules": "required|string|max:64"},
    {"name": "Max Players", "description": "", "env_variable": "MAX_PLAYERS", "default_value": "10", "user_viewable": true, "user_editable": true, "rules": "required|integer|min:1|max:100"},
    {"name": "Difficulty", "description": "", "env_variable": "DIFFICULTY", "default_value": "normal", "user_viewable": true, "user_editable": true, "rules": ["required", "in:easy,normal,hard"]},
    {"name": "PvP", "description": "", "env_variable": "PVP", "default_value": "true", "user_viewable": true, "user_editable": true, "rules": "boolean"},
    {"name": "Admin Password", "description": "", "env_variable": "ADMIN_PASSWORD", "default_value": "", "user_viewable": true, "user_editable": true, "rules": "nullable|string|max:32"},
    {"name": "App ID", "description": "", "env_variable": "SRCDS_APPID", "default_value": "123456", "user_viewable": false, "user_editable": false, "rules": "required|numeric"}
  ]
}`

func convert(t *testing.T, egg string) *Result {
	t.Helper()
	parsed, err := ParseEgg([]byte(egg))
	if err != nil {
		t.Fatal(err)
	}
	result, err := ConvertEgg(parsed, Options{Ref: "pelican-eggs/games-steamcmd@abc:demo/egg-demo.json"})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestConvertSteamcmdEgg(t *testing.T) {
	result := convert(t, steamcmdEgg)
	if result.Short != "demosurvival" {
		t.Fatalf("short %q", result.Short)
	}
	// The draft is a valid definition once the image is pinned (the egg above already is).
	if err := schema.ValidateSchema(result.YAML); err != nil {
		t.Fatalf("schema: %v\n%s", err, result.YAML)
	}
	d, err := cartridge.Parse(result.YAML)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, result.YAML)
	}
	if len(d.Install) != 1 || d.Install[0].Kind != cartridge.StageSteamcmd || d.Install[0].AppID != 123456 {
		t.Fatalf("install %+v", d.Install)
	}
	if d.Run.Stop.Via != cartridge.StopCommand || len(d.Run.Stop.Commands) != 1 || d.Run.Stop.Commands[0] != "quit" {
		t.Fatalf("stop %+v", d.Run.Stop)
	}
	if d.Run.Ready == nil || d.Run.Ready.Pattern != "Server started" {
		t.Fatalf("ready %+v", d.Run.Ready)
	}
	// The startup has quotes: shell with the variables as environment, like the yolks entrypoint.
	if !strings.Contains(d.Run.Shell, `-name "${SERVER_NAME}"`) || d.Run.Env["SERVER_NAME"] != `{{ .Setting "serverName" }}` {
		t.Fatalf("shell %q env %v", d.Run.Shell, d.Run.Env)
	}
	types := map[string]string{}
	for _, setting := range d.Settings {
		types[setting.Key] = setting.Type
	}
	want := map[string]string{"serverName": "STRING", "maxPlayers": "NUMBER", "difficulty": "STRINGENUM", "pvp": "BOOLEAN", "adminPassword": "HIDDENSTRING"}
	for key, kind := range want {
		if types[key] != kind {
			t.Errorf("setting %s: type %q, want %q", key, types[key], kind)
		}
	}
	if d.Setting("srcdsAppid") != nil {
		t.Fatal("the hidden SRCDS_APPID became a setting")
	}
	if pvp := d.Setting("pvp"); pvp == nil || pvp.Default == nil || *pvp.Default != "1" {
		t.Fatalf("boolean default not converted: %+v", pvp)
	}
	if len(d.Config) != 1 || d.Config[0].Values["server-port"] != `{{ (.Port "game").Container }}` || d.Config[0].Values["motd"] != `{{ .Setting "serverName" }}` {
		t.Fatalf("config %+v", d.Config)
	}
	if !strings.Contains(string(result.YAML), "importedSha256: ") || len(result.TODOs) == 0 {
		t.Fatalf("missing provenance or TODOs:\n%s", result.YAML)
	}
}

func TestConvertScriptEggAndPelicanObjects(t *testing.T) {
	egg := `{
	  "meta": {"version": "PLCN_v1"},
	  "name": "Tiny Server",
	  "docker_images": {"Java 21": "ghcr.io/pelican-eggs/yolks:java_21` + digest + `"},
	  "startup": "java -Xmx{{SERVER_MEMORY}}M -jar server.jar --port {{SERVER_PORT}}",
	  "config": {"files": {}, "startup": {"done": ["Done (", "Ready"]}, "stop": "^C"},
	  "scripts": {"installation": {"script": "cd /mnt/server\ncurl -fsSLo server.jar https://example.com/server-${VERSION}.jar\n", "container": "ghcr.io/parkervcp/installers:alpine"}},
	  "variables": [{"name": "Version", "description": "", "env_variable": "VERSION", "default_value": "1.0", "user_viewable": true, "user_editable": true, "rules": ["required", "string"]}]
	}`
	result := convert(t, egg)
	d, err := cartridge.Parse(result.YAML)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, result.YAML)
	}
	// Without shell syntax the startup is an exec argv with templates.
	var argv []string
	for _, item := range d.Run.Exec {
		if item.Template != nil {
			argv = append(argv, *item.Template)
		}
	}
	if strings.Join(argv, " ") != `java -Xmx{{ .Server.RamMB }}M -jar server.jar --port {{ (.Port "game").Container }}` {
		t.Fatalf("exec %v", d.Run.Exec)
	}
	if d.Run.Stop.Signal != "SIGINT" || d.Run.Ready.Pattern != `Done \(|Ready` {
		t.Fatalf("stop %+v ready %+v", d.Run.Stop, d.Run.Ready)
	}
	stage := d.Install[0]
	if stage.Kind != cartridge.StageScript || !strings.Contains(stage.Shell, `cd $IPS_DATA_PATH`) || stage.Env["VERSION"] != `{{ .Setting "version" }}` {
		t.Fatalf("script stage %+v", stage)
	}
}

func TestSettingKey(t *testing.T) {
	for env, key := range map[string]string{"SERVER_NAME": "serverName", "MAX_PLAYERS": "maxPlayers", "SRCDS_APPID": "srcdsAppid", "2FA_CODE": "v2faCode"} {
		if got := settingKey(env); got != key {
			t.Errorf("%s: %q, want %q", env, got, key)
		}
	}
}

func TestConvertRejectsInvalidShorts(t *testing.T) {
	parsed, err := ParseEgg([]byte(steamcmdEgg))
	if err != nil {
		t.Fatal(err)
	}
	// The short becomes the directory games/<short>: no path separators or dots.
	for _, short := range []string{"a/../../x", "../x", "A", "1x", "a.b", strings.Repeat("a", 33)} {
		if _, err := ConvertEgg(parsed, Options{Short: short}); err == nil {
			t.Errorf("%q accepted", short)
		}
	}
}
