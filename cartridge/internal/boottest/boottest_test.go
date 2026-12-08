package boottest

import (
	"bufio"
	"context"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

const definition = `
apiVersion: 1
short: demo
name: Demo
run:
  image: docker.io/library/debian:13@sha256:1111111111111111111111111111111111111111111111111111111111111111
  exec: [server]
ports:
  - { identifier: game, protocol: UDP, default: 27015 }
  - { identifier: rcon, protocol: TCP, default: 27020 }
query:
  protocol: rcon
  port: rcon
  passwordSetting: rconPassword
  command: status
settings:
  - key: serverName
    name: Server name
    type: STRING
    validation: { required: true }
  - key: eula
    name: EULA
    type: BOOLEAN
  - key: rconPassword
    name: RCON password
    type: HIDDENSTRING
preconditions:
  - check: { setting: eula, truthy: true }
    severity: error
    message: Accept the EULA
`

func parse(t *testing.T) *cartridge.Definition {
	t.Helper()
	d, err := cartridge.Parse([]byte(definition))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSettingsFillWhatTheStartNeeds(t *testing.T) {
	d := parse(t)
	settings, err := testSettings(d, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if settings["serverName"] != "cartridge-test" || settings["eula"] != "1" || len(settings["rconPassword"]) != 16 {
		t.Fatalf("unexpected settings %v", settings)
	}

	// Overrides win, also over the precondition.
	settings, err = testSettings(d, Options{Settings: map[string]string{"serverName": "x", "eula": "0", "rconPassword": "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if settings["serverName"] != "x" || settings["eula"] != "0" || settings["rconPassword"] != "secret" {
		t.Fatalf("overrides lost: %v", settings)
	}

	if _, err := testSettings(d, Options{Settings: map[string]string{"nope": "1"}}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("expected an error for an unknown setting, got %v", err)
	}
}

func TestReadLineTruncatesAndContinues(t *testing.T) {
	r := bufio.NewReaderSize(strings.NewReader(strings.Repeat("x", 100)+"\nready\n"), 16)
	line, err := readLine(r, 10)
	if err != nil || line != strings.Repeat("x", 10) {
		t.Fatalf("got %q, %v", line, err)
	}
	if line, err := readLine(r, 10); err != nil || line != "ready" {
		t.Fatalf("got %q, %v", line, err)
	}
}

func TestReadLineRemovesCarriageReturns(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("a\r\nb\r\r\nc\rd\n"))
	for _, want := range []string{"a", "b", "c\rd"} {
		if line, err := readLine(r, 100); err != nil || line != want {
			t.Fatalf("got %q, %v, want %q", line, err, want)
		}
	}
}

func TestCheckLimits(t *testing.T) {
	d := &cartridge.Definition{Short: "g", Requirements: cartridge.Requirements{MinRAM: 2048, MinCPUThreads: 2}}
	for _, c := range []struct {
		memory int
		cpus   float64
		ok     bool
	}{
		{0, 0, false},
		{4096, 0, false},
		{0, 4, false},
		{-1, 4, false},
		{4096, -2, false},
		{4096, math.NaN(), false},
		{4096, math.Inf(1), false},
		{1024, 4, false},
		{4096, 1, false},
		{2048, 2, true},
		{8192, 4, true},
	} {
		err := CheckLimits(d, c.memory, c.cpus)
		if (err == nil) != c.ok {
			t.Errorf("memory %d, cpus %g: want ok=%v, got %v", c.memory, c.cpus, c.ok, err)
		}
	}
}

func TestCheckCgroupLimits(t *testing.T) {
	for name, c := range map[string]struct {
		out    string
		memory int
		cpus   float64
		ok     bool
	}{
		"enforced":           {"8589934592\n0\n400000 100000\n", 8192, 4, true},
		"fractional cpus":    {"8589934592\n0\n150000 100000\n", 8192, 1.5, true},
		"no memory cap":      {"max\n0\n400000 100000\n", 8192, 4, false},
		"other memory":       {"4294967296\n0\n400000 100000\n", 8192, 4, false},
		"unlimited swap":     {"8589934592\nmax\n400000 100000\n", 8192, 4, false},
		"some swap":          {"8589934592\n1073741824\n400000 100000\n", 8192, 4, false},
		"missing swap limit": {"8589934592\n400000 100000\n", 8192, 4, false},
		"no cpu cap":         {"8589934592\n0\nmax 100000\n", 8192, 4, false},
		"other cpu":          {"8589934592\n0\n200000 100000\n", 8192, 4, false},
		"small cpu doubled":  {"8589934592\n0\n1900 100000\n", 8192, 0.01, false},
		"small cpu exact":    {"8589934592\n0\n1000 100000\n", 8192, 0.01, true},
		"cgroup v1":          {"", 8192, 4, false},
	} {
		err := checkCgroupLimits(c.out, c.memory, c.cpus)
		if (err == nil) != c.ok {
			t.Errorf("%s: want ok=%v, got %v", name, c.ok, err)
		}
	}
}

// fakeEngine writes an engine script that logs every call to a file and answers the limit probe with probe.
func fakeEngine(t *testing.T, probe string) (engine, calls string) {
	t.Helper()
	dir := t.TempDir()
	calls = filepath.Join(dir, "calls")
	engine = filepath.Join(dir, "engine")
	script := "#!/bin/sh\necho \"$*\" >> '" + strings.ReplaceAll(calls, "'", `'\''`) + "'\ncase \"$1 $2\" in\n  'run --rm') printf '" + probe + "' ;;\nesac\n"
	if err := os.WriteFile(engine, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return engine, calls
}

// flagValues returns the values of the given flags in an engine call.
func flagValues(call string, names ...string) []string {
	fields := strings.Fields(call)
	var values []string
	for _, name := range names {
		for i, field := range fields {
			if field == name && i+1 < len(fields) {
				values = append(values, name+"="+fields[i+1])
			}
		}
	}
	return values
}

func TestStartNeverLaunchesTheGameWithoutEnforcedLimits(t *testing.T) {
	engine, calls := fakeEngine(t, `max\n0\nmax 100000\n`)
	tt := &test{d: &cartridge.Definition{Short: "demo"}, opts: Options{Engine: engine, Image: "img", MemoryMB: 4096, CPUs: 2, Log: io.Discard}, container: "c", volume: "v"}
	err := tt.start(context.Background(), &Phase{})
	if err == nil || !strings.Contains(err.Error(), "does not enforce the memory limit") {
		t.Fatalf("want the rejection of the missing memory limit, got %v", err)
	}
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	callList := strings.Split(strings.TrimSpace(string(data)), "\n")
	if !strings.HasPrefix(callList[0], "run --rm") {
		t.Fatalf("the probe did not run first: %q", callList)
	}
	for _, call := range callList {
		if strings.HasPrefix(call, "run -d") {
			t.Fatalf("the game was launched: %s", call)
		}
	}
}

func TestStartUsesTheProbedLimits(t *testing.T) {
	engine, calls := fakeEngine(t, `4294967296\n0\n200000 100000\n`)
	tt := &test{d: &cartridge.Definition{Short: "demo"}, opts: Options{Engine: engine, Image: "img", MemoryMB: 4096, CPUs: 2, Log: io.Discard}, container: "c", volume: "v"}
	if err := tt.start(context.Background(), &Phase{}); err != nil {
		t.Fatal(err)
	}
	tt.console.close()
	data, _ := os.ReadFile(calls)
	var probe, launch string
	for _, call := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		switch {
		case strings.HasPrefix(call, "run --rm"):
			probe = call
		case strings.HasPrefix(call, "run -d"):
			launch = call
		}
	}
	names := []string{"--cgroupns", "--memory", "--memory-swap", "--cpus"}
	if probe == "" || launch == "" || strings.Join(flagValues(probe, names...), " ") != strings.Join(flagValues(launch, names...), " ") {
		t.Fatalf("probe and launch differ:\n%s\n%s", probe, launch)
	}
	if got := strings.Join(flagValues(launch, names...), " "); got != "--cgroupns=private --memory=4096m --memory-swap=4096m --cpus=2" {
		t.Fatalf("launch limits: %s", got)
	}
}
