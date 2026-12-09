// Package boottest boot-tests the game image of a game definition (`cartridge test`, cartridge SPEC §16) with
// the container engine of the machine: start (the image installs the game on the first start) → ready → query →
// graceful stop → restart (the installed game, idempotent file operations) → ready → stop. The platform runs the same
// image with its own start plan; its canary test covers that path.
package boottest

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/query"
)

// Phases of a boot test, in order.
const (
	PhaseStart    = "start"
	PhaseReady    = "ready"
	PhaseQuery    = "query"
	PhaseStop     = "stop"
	PhaseRestart  = "restart"
	PhaseReady2   = "ready-after-restart"
	PhaseStopLast = "stop-after-restart"
)

// Phase statuses.
const (
	StatusOK   = "ok"
	StatusFail = "fail"
	StatusSkip = "skip"
)

// settleTime is how long a server without ready pattern and query has to keep running to count as ready.
const settleTime = 30 * time.Second

// consoleLines is the number of console lines kept for the report of a failed phase.
const consoleLines = 40

// Options configure a boot test.
type Options struct {
	// Engine is the container engine command (docker or podman).
	Engine string
	// Image is the game image to test.
	Image string
	// Variant is the value of the image variant setting of the image ("" without variants).
	Variant string
	// Settings override setting values (keys of the definition).
	Settings map[string]string
	// ReadyTimeout bounds the first start including the installation; the restart gets the same time.
	ReadyTimeout time.Duration
	// QueryTimeout bounds the query attempts after the server is ready.
	QueryTimeout time.Duration
	// Keep keeps the container and the data volume (for debugging).
	Keep bool
	// MemoryMB is the hard memory limit of the container in MiB (--memory, swap included). Required: without a
	// limit the runner reads the RAM of the whole host from the cgroup, and the definition sizes the server by it.
	MemoryMB int
	// CPUs is the CPU limit of the container (--cpus). Required.
	CPUs float64
	// Log receives progress and the console of the server.
	Log io.Writer
}

// Phase is one step of the report.
type Phase struct {
	Name       string         `json:"name"`
	Status     string         `json:"status"`
	DurationMs int64          `json:"durationMs"`
	Error      string         `json:"error,omitempty"`
	Detail     map[string]any `json:"detail,omitempty"`
	Console    []string       `json:"console,omitempty"`
}

// Report is the result of a boot test.
type Report struct {
	Short     string  `json:"short"`
	Image     string  `json:"image"`
	OK        bool    `json:"ok"`
	Container string  `json:"container,omitempty"`
	Volume    string  `json:"volume,omitempty"`
	Phases    []Phase `json:"phases"`
}

type test struct {
	d         *cartridge.Definition
	opts      Options
	plan      *cartridge.StartPlan
	ready     *regexp.Regexp
	env       []string
	container string
	volume    string
	report    Report
	console   *console
	// started is set once the game container was created; before that there is nothing to keep or remove.
	started bool
}

// Run boot-tests the image of d. It returns the report; an error only for problems before the first phase (settings
// that do not allow a start, an invalid ready pattern).
func Run(ctx context.Context, d *cartridge.Definition, opts Options) (*Report, error) {
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	if opts.ReadyTimeout <= 0 {
		opts.ReadyTimeout = 30 * time.Minute
	}
	if opts.QueryTimeout <= 0 {
		opts.QueryTimeout = 3 * time.Minute
	}
	if err := CheckLimits(d, opts.MemoryMB, opts.CPUs); err != nil {
		return nil, err
	}
	t := &test{d: d, opts: opts, report: Report{Short: d.Short, Image: opts.Image}}
	settings, err := testSettings(d, opts)
	if err != nil {
		return nil, err
	}
	values := cartridge.DefaultValues(d)
	for key, value := range settings {
		values.Settings[key] = value
	}
	if t.plan, err = cartridge.Render(d, values); err != nil {
		return nil, err
	}
	if blocking := t.plan.Blocking(); len(blocking) > 0 {
		var messages []string
		for _, precondition := range blocking {
			messages = append(messages, precondition.Message.Text("en"))
		}
		return nil, errors.New("the settings do not allow a start (set them with -set key=value): " + strings.Join(messages, "; "))
	}
	if t.plan.Ready != nil && t.plan.Ready.Pattern != "" {
		if t.ready, err = regexp.Compile(t.plan.Ready.Pattern); err != nil {
			return nil, fmt.Errorf("invalid ready pattern: %w", err)
		}
	}
	for key, value := range settings {
		if opts.Variant != "" && d.Run.ImageVariants != nil && key == d.Run.ImageVariants.Setting {
			continue // part of the image
		}
		t.env = append(t.env, cartridge.EnvName(key)+"="+value)
	}
	suffix := randomString(6)
	t.container = "cartridge-test-" + d.Short + "-" + suffix
	t.volume = t.container + "-data"
	defer t.cleanup()
	t.run(ctx)
	if opts.Keep && t.started {
		t.report.Container, t.report.Volume = t.container, t.volume
	}
	t.report.OK = true
	for _, phase := range t.report.Phases {
		if phase.Status == StatusFail {
			t.report.OK = false
		}
	}
	return &t.report, nil
}

func (t *test) run(ctx context.Context) {
	steps := []struct {
		name string
		fn   func(context.Context, *Phase) error
	}{
		{PhaseStart, t.start},
		{PhaseReady, t.waitReady},
		{PhaseQuery, t.query},
		{PhaseStop, t.stop},
		{PhaseRestart, t.restart},
		{PhaseReady2, t.waitReady},
		{PhaseStopLast, t.stop},
	}
	for i, step := range steps {
		if ctx.Err() != nil {
			t.skip(steps[i:], "interrupted")
			return
		}
		phase := Phase{Name: step.name, Status: StatusOK}
		fmt.Fprintf(t.opts.Log, "==> %s\n", step.name)
		started := time.Now()
		err := step.fn(ctx, &phase)
		phase.DurationMs = time.Since(started).Milliseconds()
		if errors.Is(err, errSkip) {
			phase.Status = StatusSkip
			err = nil
		}
		if err != nil {
			phase.Status, phase.Error = StatusFail, err.Error()
			if t.console != nil {
				phase.Console = t.console.tail()
			}
		}
		fmt.Fprintf(t.opts.Log, "<== %s: %s%s (%s)\n", step.name, phase.Status, errSuffix(phase.Error), time.Duration(phase.DurationMs)*time.Millisecond)
		t.report.Phases = append(t.report.Phases, phase)
		if err != nil {
			t.skip(steps[i+1:], "an earlier phase failed")
			return
		}
	}
}

func (t *test) skip(steps []struct {
	name string
	fn   func(context.Context, *Phase) error
}, reason string) {
	for _, step := range steps {
		t.report.Phases = append(t.report.Phases, Phase{Name: step.name, Status: StatusSkip, Error: reason})
	}
}

var errSkip = errors.New("skipped")

func errSuffix(message string) string {
	if message == "" {
		return ""
	}
	return ": " + message
}

// start creates the data volume and runs the container like the quick start of the README.
func (t *test) start(ctx context.Context, p *Phase) error {
	if err := t.verifyLimits(ctx); err != nil {
		return err
	}
	memory := strconv.Itoa(t.opts.MemoryMB) + "m"
	// A private cgroup namespace, so that the runner reads the limits of the container at /sys/fs/cgroup.
	// A terminal (-t) like on the platform (ipsd) and in the README of the images: srcds, Wine and Unreal servers
	// buffer their output when stdout is a pipe, so the ready line would stay in the buffer.
	args := []string{"run", "-d", "-i", "-t", "--platform", "linux/amd64", "--cgroupns", "private", "--name", t.container,
		"-v", t.volume + ":" + t.d.Run.DataPath,
		"--stop-timeout", strconv.Itoa(t.stopTimeout()),
		// Hard limits: the memory includes swap, so the container cannot push the host into swapping.
		"--memory", memory, "--memory-swap", memory,
		"--cpus", strconv.FormatFloat(t.opts.CPUs, 'f', -1, 64)}
	if filepath.Base(t.opts.Engine) == "podman" {
		// Rootless podman logs to journald by default, which podman logs cannot read back on many hosts.
		args = append(args, "--log-driver", "k8s-file")
	}
	for _, port := range t.d.Ports {
		args = append(args, "-p", fmt.Sprintf("%d:%d/%s", port.Default, port.Default, strings.ToLower(port.Protocol)))
	}
	for _, env := range t.env {
		args = append(args, "-e", env)
	}
	// Credentials only from the environment of the test, never in the arguments.
	for _, name := range []string{"STEAM_USERNAME", "STEAM_PASSWORD", "CURSEFORGE_API_KEY"} {
		if os.Getenv(name) != "" {
			args = append(args, "-e", name)
		}
	}
	args = append(args, t.opts.Image)
	// Also a failed run can leave a created container behind, which the cleanup removes.
	t.started = true
	if _, err := t.engine(ctx, args...); err != nil {
		return err
	}
	p.Detail = map[string]any{"container": t.container}
	t.console = t.follow(time.Time{})
	return nil
}

// stopTimeout is the stop timeout of the container: the timeout of the definition plus a margin for the runner.
func (t *test) stopTimeout() int { return t.d.Run.Stop.TimeoutSeconds + 5 }

// waitReady waits for the ready pattern; without one for a successful query, else for settleTime of running.
func (t *test) waitReady(ctx context.Context, p *Phase) error {
	ctx, cancel := context.WithTimeout(ctx, t.opts.ReadyTimeout)
	defer cancel()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	since := time.Now()
	for {
		switch {
		case t.ready != nil:
			if line, ok := t.console.matched(); ok {
				p.Detail = map[string]any{"line": line}
				return nil
			}
		case t.plan.Query.Protocol != cartridge.QueryNone && t.plan.Query.Protocol != "":
			if result, err := query.Run(ctx, "127.0.0.1", &t.plan.Query); err == nil {
				p.Detail = map[string]any{"by": "query", "result": result}
				return nil
			}
		default:
			if time.Since(since) >= settleTime {
				p.Detail = map[string]any{"by": "running for " + settleTime.String() + " (no ready pattern, no query)"}
				return nil
			}
		}
		if running, code, err := t.state(ctx); err == nil && !running {
			return fmt.Errorf("the container exited with code %d before it was ready", code)
		}
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("not ready within %s", t.opts.ReadyTimeout)
			}
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// query queries the server until it answers or the query timeout passes.
func (t *test) query(ctx context.Context, p *Phase) error {
	if t.plan.Query.Protocol == cartridge.QueryNone || t.plan.Query.Protocol == "" {
		return errSkip
	}
	ctx, cancel := context.WithTimeout(ctx, t.opts.QueryTimeout)
	defer cancel()
	var last error
	for {
		result, err := query.Run(ctx, "127.0.0.1", &t.plan.Query)
		if err == nil {
			p.Detail = map[string]any{"protocol": t.plan.Query.Protocol, "result": result}
			return nil
		}
		last = err
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s query: %w", t.plan.Query.Protocol, last)
		case <-time.After(5 * time.Second):
		}
	}
}

// stop stops the container like docker stop and requires a graceful stop within the stop timeout.
func (t *test) stop(ctx context.Context, p *Phase) error {
	started := time.Now()
	if _, err := t.engine(ctx, "stop", "-t", strconv.Itoa(t.stopTimeout()), t.container); err != nil {
		return err
	}
	took := time.Since(started)
	t.console.close()
	_, code, err := t.state(ctx)
	if err != nil {
		return err
	}
	p.Detail = map[string]any{"exitCode": code, "via": t.d.Run.Stop.Via, "seconds": took.Round(100 * time.Millisecond).Seconds()}
	// The runner kills the game after timeoutSeconds, the engine the container 5 seconds later. An exit code 137
	// before that is the game's own: Rust ends itself with SIGKILL right after the save of its quit.
	if took >= time.Duration(t.d.Run.Stop.TimeoutSeconds)*time.Second {
		return fmt.Errorf("the server did not stop within %ds and was killed (exit code %d)", t.stopTimeout(), code)
	}
	return nil
}

// restart starts the stopped container again: the second start uses the installed game and applies the file
// operations again.
func (t *test) restart(ctx context.Context, p *Phase) error {
	since := time.Now()
	if _, err := t.engine(ctx, "start", t.container); err != nil {
		return err
	}
	t.console = t.follow(since)
	return nil
}

// state returns whether the container runs and its exit code.
func (t *test) state(ctx context.Context) (bool, int, error) {
	out, err := t.engine(ctx, "inspect", "--format", "{{.State.Running}} {{.State.ExitCode}}", t.container)
	if err != nil {
		return false, 0, err
	}
	running, code, _ := strings.Cut(strings.TrimSpace(out), " ")
	n, _ := strconv.Atoi(code)
	return running == "true", n, nil
}

// cleanup removes the container and the volume unless Keep is set.
func (t *test) cleanup() {
	if t.console != nil {
		t.console.close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if !t.started {
		return
	}
	if t.opts.Keep {
		fmt.Fprintf(t.opts.Log, "kept container %s and volume %s\n", t.container, t.volume)
		return
	}
	_, _ = t.engine(ctx, "rm", "-f", t.container)
	_, _ = t.engine(ctx, "volume", "rm", "-f", t.volume)
}

// engine runs an engine command and returns its stdout.
func (t *test) engine(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, t.opts.Engine, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", t.opts.Engine, args[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// follow streams the console of the container (from since; zero: from the start) into the log and a console buffer.
func (t *test) follow(since time.Time) *console {
	c := &console{ready: t.ready, done: make(chan struct{})}
	args := []string{"logs", "-f"}
	if !since.IsZero() {
		args = append(args, "--since", since.UTC().Format(time.RFC3339))
	}
	cmd := exec.Command(t.opts.Engine, append(args, t.container)...)
	reader, writer := io.Pipe()
	cmd.Stdout, cmd.Stderr = writer, writer
	if err := cmd.Start(); err != nil {
		c.add("cartridge test: cannot follow the console: " + err.Error())
		close(c.done)
		return c
	}
	c.cmd = cmd
	go func() {
		_ = cmd.Wait()
		writer.Close()
	}()
	go func() {
		defer close(c.done)
		// Read on after overlong lines (truncated), so the pipe never stalls the followed console.
		lines := bufio.NewReaderSize(reader, 64<<10)
		for {
			line, err := readLine(lines, maxLineLength)
			if line != "" || err == nil {
				fmt.Fprintf(t.opts.Log, "  | %s\n", line)
				c.add(line)
			}
			if err != nil {
				return
			}
		}
	}()
	return c
}

// maxLineLength truncates console lines.
const maxLineLength = 1 << 20

// readLine reads one line without the line break; the part beyond limit is discarded. The terminal of the container
// ends lines with CR LF, a game that writes CR LF itself with CR CR LF: every carriage return at the end is removed.
func readLine(r *bufio.Reader, limit int) (string, error) {
	var line []byte
	for {
		chunk, isPrefix, err := r.ReadLine()
		if len(line) < limit {
			line = append(line, chunk[:min(len(chunk), limit-len(line))]...)
		}
		if err != nil || !isPrefix {
			return strings.TrimRight(string(line), "\r"), err
		}
	}
}

// console is the followed console of the container.
type console struct {
	mu        sync.Mutex
	lines     []string
	ready     *regexp.Regexp
	match     string
	matchedOK bool
	cmd       *exec.Cmd
	done      chan struct{}
}

func (c *console) add(line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, line)
	if len(c.lines) > consoleLines {
		c.lines = c.lines[len(c.lines)-consoleLines:]
	}
	if c.ready != nil && !c.matchedOK && c.ready.MatchString(line) {
		c.match, c.matchedOK = line, true
	}
}

func (c *console) matched() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.match, c.matchedOK
}

func (c *console) tail() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.lines...)
}

// close stops following and waits until the buffered lines are read.
func (c *console) close() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
	}
}

// testSettings returns the setting values of the test: the overrides, then values the start needs (required settings
// without a value, settings an error precondition requires to be true) and a password for queries that need one.
func testSettings(d *cartridge.Definition, opts Options) (map[string]string, error) {
	settings := map[string]string{}
	if opts.Variant != "" && d.Run.ImageVariants != nil {
		settings[d.Run.ImageVariants.Setting] = opts.Variant
	}
	for key, value := range opts.Settings {
		if d.Setting(key) == nil {
			return nil, fmt.Errorf("unknown setting %q", key)
		}
		settings[key] = value
	}
	resolved := cartridge.ResolveSettings(d, cartridge.Values{Settings: settings})
	var missing []string
	for _, setting := range d.Settings {
		if _, set := settings[setting.Key]; set || resolved[setting.Key] != "" || setting.Generate != nil {
			continue
		}
		if setting.Validation != nil && setting.Validation.Required {
			switch setting.Type {
			case cartridge.SettingString, cartridge.SettingMultilineString:
				settings[setting.Key] = "cartridge-test"
			case cartridge.SettingHiddenString:
				settings[setting.Key] = randomString(16)
			default:
				missing = append(missing, setting.Key)
			}
		}
	}
	for _, precondition := range d.Preconditions {
		check := precondition.Check
		if precondition.Severity == "error" && check.Setting != "" && check.Truthy != nil && *check.Truthy && !cartridge.Truthy(resolved[check.Setting]) {
			if _, set := opts.Settings[check.Setting]; !set {
				settings[check.Setting] = "1"
			}
		}
	}
	if key := d.Query.PasswordSetting; key != "" {
		if _, set := settings[key]; !set {
			settings[key] = randomString(16)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("set the required settings with -set key=value: %s", strings.Join(missing, ", "))
	}
	return settings, nil
}

func randomString(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}

// CheckLimits requires the memory and CPU limits of the container and refuses limits below the requirements of the
// definition: the test then does not fit the budget of the host and must be skipped. The CLI calls it before it builds
// the image, Run again for direct callers.
func CheckLimits(d *cartridge.Definition, memoryMB int, cpus float64) error {
	if memoryMB <= 0 || cpus <= 0 || math.IsNaN(cpus) || math.IsInf(cpus, 0) {
		return errors.New("a boot test needs a positive memory limit (MiB) and a finite, positive CPU limit: without them the server sizes itself by the whole host")
	}
	if min := d.Requirements.MinRAM; min > 0 && memoryMB < min {
		return fmt.Errorf("memory limit %d MiB is below the minimum RAM of %s (%d MiB)", memoryMB, d.Short, min)
	}
	if min := d.Requirements.MinCPUThreads; min > 0 && cpus < min {
		return fmt.Errorf("CPU limit %g is below the minimum CPU threads of %s (%g)", cpus, d.Short, min)
	}
	return nil
}

// verifyLimits starts a short container of the image with the limits of the test and reads the cgroup v2 files that
// the runner sizes the server by (memory.max, cpu.max). It fails when the engine does not enforce the limits (e.g.
// rootless without a cgroup driver) or the host has cgroup v1, where the runner would read the RAM of the host: the
// game is never started without a working limit.
func (t *test) verifyLimits(ctx context.Context) error {
	memory := strconv.Itoa(t.opts.MemoryMB) + "m"
	out, err := t.engine(ctx, "run", "--rm", "--platform", "linux/amd64", "--cgroupns", "private",
		"--memory", memory, "--memory-swap", memory, "--cpus", strconv.FormatFloat(t.opts.CPUs, 'f', -1, 64),
		"--entrypoint", "cat", t.opts.Image,
		"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory.swap.max", "/sys/fs/cgroup/cpu.max")
	if err != nil {
		return fmt.Errorf("cannot verify the container limits (cgroup v2 is required): %w", err)
	}
	return checkCgroupLimits(out, t.opts.MemoryMB, t.opts.CPUs)
}

// checkCgroupLimits compares the content of memory.max, memory.swap.max and cpu.max with the requested limits: the
// memory exactly, no swap at all, and the CPU quota up to the rounding to whole microseconds.
func checkCgroupLimits(out string, memoryMB int, cpus float64) error {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 3 {
		return fmt.Errorf("unexpected cgroup limits %q (cgroup v2 with swap accounting is required)", out)
	}
	limit, err := strconv.ParseInt(strings.TrimSpace(lines[0]), 10, 64)
	if err != nil || limit != int64(memoryMB)<<20 {
		return fmt.Errorf("the engine does not enforce the memory limit: memory.max is %q, want %d", strings.TrimSpace(lines[0]), int64(memoryMB)<<20)
	}
	if swap := strings.TrimSpace(lines[1]); swap != "0" {
		return fmt.Errorf("the engine does not disable swap: memory.swap.max is %q, want 0", swap)
	}
	fields := strings.Fields(lines[2])
	if len(fields) != 2 || fields[0] == "max" {
		return fmt.Errorf("the engine does not enforce the CPU limit: cpu.max is %q", strings.TrimSpace(lines[2]))
	}
	quota, err1 := strconv.ParseFloat(fields[0], 64)
	period, err2 := strconv.ParseFloat(fields[1], 64)
	if err1 != nil || err2 != nil || period <= 0 || math.Abs(quota-cpus*period) > 1 {
		return fmt.Errorf("the engine does not enforce the CPU limit: cpu.max is %q, want %g CPUs", strings.TrimSpace(lines[2]), cpus)
	}
	return nil
}
