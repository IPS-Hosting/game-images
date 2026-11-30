//go:build linux

package runner

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"os"
	"os/signal"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/fetch"
)

// Files of the game image.
const (
	// ImageEnvPath holds the environment of the image at build time (snapshot-env). A variable that still has its
	// image value is not a setting: the base images set variables of their own (VERSION, TYPE, ...).
	ImageEnvPath = "/cartridge/image-env.json"
	// BaseCommandPath holds the JSON argv of the base image, used for definitions without run.exec and run.shell.
	BaseCommandPath = "/cartridge/base-command.json"
)

// Files of the standalone mode in the data directory.
const (
	stateDir      = ".cartridge"
	generatedFile = stateDir + "/generated-settings.json"
	installedFile = stateDir + "/installed"
	runscriptFile = stateDir + "/steamcmd-runscript.txt"
	steamHomeDir  = stateDir + "/steam"
	steamcmdDir   = stateDir + "/steamcmd"
)

// Environment variables of the standalone mode.
const (
	envDefinition = "CARTRIDGE_DEFINITION"
	envVariant    = "CARTRIDGE_VARIANT"
	envUpdate     = "CARTRIDGE_UPDATE"
	envValidate   = "CARTRIDGE_VALIDATE"
	envPublicIP   = "CARTRIDGE_PUBLIC_IP"
	envUID        = "PUID"
	envGID        = "PGID"
	envSteamUser  = "STEAM_USERNAME"
	envSteamPass  = "STEAM_PASSWORD"
	envCurseForge = "CURSEFORGE_API_KEY"
)

// defaultID is the user and group the game runs as when the container starts as root.
const defaultID = 1000

// Run is `cartridge run`, the entrypoint of the game image ipshosting/<short>: it runs the
// game without an engine (SPEC §10):
//  1. as root: create the data directory, hand it to PUID:PGID (default 1000) and drop the privileges;
//  2. read the settings from the environment (SERVER_NAME=... for the setting serverName) and generate the
//     values of generated settings once (stored in the data directory);
//  3. run the install stages on the first start, after a change of the definition, and with CARTRIDGE_UPDATE=1
//     (default for steamcmd games: every start updates the game);
//  4. render the start plan, install its mods (with the user's own CurseForge API key, CURSEFORGE_API_KEY), apply
//     the config files and hooks and supervise the game as PID 1. docker stop is translated into the stop of the
//     definition (stop command on stdin or stop signal).
//
// It returns the exit code of the game.
func Run(log *slog.Logger) (int, error) {
	// docker stop before the game runs (chown, downloads, between install stages): PID 1 has no default handler, so
	// without this the signal is dropped and the container is killed after the stop timeout.
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	// The environment of PID 1 holds STEAM_PASSWORD and CURSEFORGE_API_KEY, which the children never get (childEnv).
	// A container started with --user keeps PID 1 dumpable, so any process of the same uid (the game, its mods and
	// plugins) could read them from /proc/1/environ. Not dumpable, /proc/1 belongs to root.
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, 0, 0); errno != 0 {
		return 0, fmt.Errorf("prctl(PR_SET_DUMPABLE): %w", errno)
	}

	file := os.Getenv(envDefinition)
	if file == "" {
		file = cartridge.DefinitionInImage
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	d, err := cartridge.Parse(data)
	if err != nil {
		return 0, err
	}
	dataPath := d.Run.DataPath

	if os.Getuid() == 0 {
		uid, gid, err := targetIDs()
		if err != nil {
			return 0, err
		}
		if err := prepareAsRoot(d, uid, gid, log); err != nil {
			return 0, err
		}
		if err := dropPrivileges(uid, gid); err != nil {
			return 0, err
		}
	}

	root, err := os.OpenRoot(dataPath)
	if err != nil {
		return 0, fmt.Errorf("the data directory %s is not usable: %w", dataPath, err)
	}
	defer root.Close()
	if err := root.MkdirAll(stateDir, 0o700); err != nil {
		return 0, fmt.Errorf("the data directory %s is not writable by uid %d: %w", dataPath, os.Getuid(), err)
	}

	values, err := standaloneValues(d, root, readImageEnv(), log)
	if err != nil {
		return 0, err
	}
	if err := install(ctx, d, values, root, log); err != nil {
		if ctx.Err() != nil {
			return stoppedCode, nil
		}
		return 0, err
	}
	if ctx.Err() != nil {
		return stoppedCode, nil
	}

	plan, err := cartridge.Render(d, values)
	if err != nil {
		return 0, err
	}
	if blocking := plan.Blocking(); len(blocking) > 0 {
		var messages []string
		for _, precondition := range blocking {
			messages = append(messages, precondition.Message.Text("en"))
		}
		return 0, errors.New("the settings do not allow a start: " + strings.Join(messages, "; "))
	}
	command := plan.Command
	if len(command) == 0 {
		if command, err = readBaseCommand(); err != nil {
			return 0, err
		}
	}
	if err := installMods(ctx, d, plan.Mods, root, dataPath, log); err != nil {
		if ctx.Err() != nil {
			return stoppedCode, nil
		}
		return 0, err
	}
	// A stop that arrived while the mods were installed: the game is not started, as supervise would never see the
	// signal (it subscribes when the game starts).
	if ctx.Err() != nil {
		return stoppedCode, nil
	}
	initPlan := &Plan{DataPath: dataPath, WorkingDir: plan.WorkingDir, Command: command, Config: plan.Config, Hooks: plan.PreStart}
	if err := prepare(initPlan, log); err != nil {
		return 0, err
	}
	log.Info("cartridge: starting " + d.Name.Text("en"))
	return supervise(process{Command: command, Dir: plan.WorkingDir, Env: childEnv(plan.Env), Stop: &plan.Stop})
}

// targetIDs returns PUID and PGID (default 1000).
func targetIDs() (int, int, error) {
	ids := [2]int{defaultID, defaultID}
	for i, name := range []string{envUID, envGID} {
		if value := os.Getenv(name); value != "" {
			id, err := strconv.Atoi(value)
			if err != nil || id <= 0 || id > 1<<31-2 {
				return 0, 0, fmt.Errorf("%s must be a positive number (not root), got %q", name, value)
			}
			ids[i] = id
		}
	}
	return ids[0], ids[1], nil
}

// prepareAsRoot creates the data directory and the tmpfs targets of the definition (writable scratch directories of
// the game) and hands them to uid:gid. The data directory is changed recursively only when its owner differs, i.e.
// on the first start of a new volume or after a change of PUID.
func prepareAsRoot(d *cartridge.Definition, uid int, gid int, log *slog.Logger) error {
	if err := os.MkdirAll(d.Run.DataPath, 0o755); err != nil {
		return err
	}
	info, err := os.Stat(d.Run.DataPath)
	if err != nil {
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && (int(stat.Uid) != uid || int(stat.Gid) != gid) {
		log.Info(fmt.Sprintf("cartridge: handing %s to %d:%d", d.Run.DataPath, uid, gid))
		if err := chownTree(d.Run.DataPath, uid, gid); err != nil {
			return err
		}
	}
	for _, target := range d.Run.Tmpfs {
		if err := os.MkdirAll(target, 0o755); err != nil {
			return err
		}
		// World-writable directories such as /tmp stay as they are.
		if info, err := os.Stat(target); err != nil || info.Mode().Perm()&0o002 != 0 {
			continue
		}
		if err := chownTree(target, uid, gid); err != nil {
			return err
		}
	}
	return nil
}

// chownTree changes the owner of a directory tree without following symlinks. It walks through an os.Root, so a
// directory that the game swaps for a symlink while the walk runs (e.g. to /etc) can never lead outside the tree.
func chownTree(dir string, uid int, gid int) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(name string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return root.Lchown(name, uid, gid)
	})
}

// dropPrivileges switches all threads to uid:gid, with gid as the only supplementary group.
func dropPrivileges(uid int, gid int) error {
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	if err := syscall.Setuid(uid); err != nil {
		return err
	}
	if os.Getuid() == 0 {
		return errors.New("failed to drop root privileges")
	}
	return nil
}

// SnapshotEnv is `cartridge snapshot-env <file>`: it records the current environment as JSON
// (build step of the game image).
func SnapshotEnv(file string) error {
	env := map[string]string{}
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

// readImageEnv reads the environment of the image; a missing file means none.
func readImageEnv() map[string]string {
	env := map[string]string{}
	if data, err := os.ReadFile(ImageEnvPath); err == nil {
		_ = json.Unmarshal(data, &env)
	}
	return env
}

// lookupSetting returns the value of an environment variable that the user set. A variable with its image value
// belongs to the base image.
func lookupSetting(name string, imageEnv map[string]string) (string, bool) {
	value, ok := os.LookupEnv(name)
	if image, inImage := imageEnv[name]; ok && inImage && image == value {
		return "", false
	}
	return value, ok
}

// standaloneValues builds the render inputs from the environment.
func standaloneValues(d *cartridge.Definition, root *os.Root, imageEnv map[string]string, log *slog.Logger) (cartridge.Values, error) {
	values := cartridge.Values{Settings: map[string]string{}, Ports: map[string]cartridge.PortInfo{}, Timezone: os.Getenv("TZ")}
	if values.Timezone == "" {
		values.Timezone = "UTC"
	}

	for _, setting := range d.Settings {
		if value, ok := lookupSetting(cartridge.EnvName(setting.Key), imageEnv); ok {
			values.Settings[setting.Key] = value
		}
	}

	if variants := d.Run.ImageVariants; variants != nil {
		variant := os.Getenv(envVariant)
		if _, ok := variants.Images[variant]; !ok {
			return values, fmt.Errorf("the image has no valid %s (%q)", envVariant, variant)
		}
		if chosen, ok := values.Settings[variants.Setting]; ok && chosen != variant {
			return values, fmt.Errorf("this image contains %s=%s; for %s use another image tag (%s)", cartridge.EnvName(variants.Setting), variant, chosen, variantTags(d))
		}
		values.Settings[variants.Setting] = variant
	}

	if err := generateSettings(d, root, values.Settings, log); err != nil {
		return values, err
	}

	var missing []string
	resolved := cartridge.ResolveSettings(d, values)
	for _, setting := range d.Settings {
		if setting.Validation != nil && setting.Validation.Required && strings.TrimSpace(resolved[setting.Key]) == "" {
			missing = append(missing, cartridge.EnvName(setting.Key))
		}
	}
	if len(missing) > 0 {
		return values, fmt.Errorf("required settings are missing, set %s", strings.Join(missing, ", "))
	}

	for _, port := range d.Ports {
		number := port.Default
		name := cartridge.PortEnvName(port.Identifier)
		if value := os.Getenv(name); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 || parsed > 65535 {
				return values, fmt.Errorf("%s must be a port number, got %q", name, value)
			}
			number = parsed
		}
		values.Ports[port.Identifier] = cartridge.PortInfo{Container: number, Exposed: number, Protocol: port.Protocol}
	}

	values.Server = cartridge.ServerInfo{ID: 1, IPv4: os.Getenv(envPublicIP), CpuThreads: cpuThreads(), RamMB: ramMB(), DiskGB: diskGB(d.Run.DataPath)}
	return values, nil
}

// generateSettings fills empty generated settings (passwords, tokens) with random values, once: they are stored in
// the data directory and reused on every start.
func generateSettings(d *cartridge.Definition, root *os.Root, settings map[string]string, log *slog.Logger) error {
	generated := map[string]string{}
	if data, err := root.ReadFile(generatedFile); err == nil {
		if err := json.Unmarshal(data, &generated); err != nil {
			return fmt.Errorf("%s: %w", generatedFile, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	changed := false
	resolved := cartridge.ResolveSettings(d, cartridge.Values{Settings: settings})
	for _, setting := range d.Settings {
		// A variable set to an empty value keeps the setting empty (for example no admin password).
		if _, set := settings[setting.Key]; setting.Generate == nil || set || resolved[setting.Key] != "" {
			continue
		}
		value, ok := generated[setting.Key]
		if !ok {
			var err error
			if value, err = randomValue(setting.Generate.Length, setting.Generate.Charset); err != nil {
				return err
			}
			generated[setting.Key] = value
			changed = true
			log.Info(fmt.Sprintf("cartridge: generated a value for %s, stored in %s", cartridge.EnvName(setting.Key), path.Join(d.Run.DataPath, generatedFile)))
		}
		settings[setting.Key] = value
	}
	if !changed {
		return nil
	}
	data, err := json.MarshalIndent(generated, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(root, generatedFile, data, 0o600)
}

func randomValue(length int, charset string) (string, error) {
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	if charset == cartridge.CharsetHex {
		alphabet = "0123456789abcdef"
	}
	out := make([]byte, length)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out), nil
}

// install runs the install stages and the post-install hooks when needed (see Run).
func install(ctx context.Context, d *cartridge.Definition, values cartridge.Values, root *os.Root, log *slog.Logger) error {
	// A killed steamcmd stage leaves its runscript (with the Steam password of a host login) behind.
	_ = root.Remove(runscriptFile)
	plan, err := cartridge.RenderInstall(d, values, cartridge.InstallOptions{})
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(sum[:])

	hasSteamcmd := slices.ContainsFunc(plan.Stages, func(stage cartridge.PlanStage) bool { return stage.Steamcmd != nil })
	update, err := envBool(envUpdate, hasSteamcmd)
	if err != nil {
		return err
	}
	validate, err := envBool(envValidate, false)
	if err != nil {
		return err
	}
	installed, _ := root.ReadFile(installedFile)
	if string(installed) == fingerprint && !update && !validate {
		return nil
	}
	if validate {
		if plan, err = cartridge.RenderInstall(d, values, cartridge.InstallOptions{Validate: true}); err != nil {
			return err
		}
	}

	// A plain update of a complete install must not keep the server offline (Steam down, steamcmd flaking): the
	// existing install starts. A first install, a changed plan and a requested validation must succeed.
	onlyUpdate := string(installed) == fingerprint && !validate
	for i, stage := range plan.Stages {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Info(fmt.Sprintf("cartridge: install stage %d/%d (%s)", i+1, len(plan.Stages), stage.Kind))
		if err := runStage(ctx, d, stage, root); err != nil {
			if onlyUpdate && ctx.Err() == nil {
				log.Warn(fmt.Sprintf("cartridge: the update failed, starting the installed version: install stage %d (%s): %v", i+1, stage.Kind, err))
				return nil
			}
			return fmt.Errorf("install stage %d (%s): %w", i+1, stage.Kind, err)
		}
	}
	if err := Apply(root, &Plan{DataPath: d.Run.DataPath, Hooks: plan.PostInstall}, log); err != nil {
		return err
	}
	return writeFileAtomic(root, installedFile, []byte(fingerprint), 0o644)
}

func runStage(ctx context.Context, d *cartridge.Definition, stage cartridge.PlanStage, root *os.Root) error {
	switch {
	case stage.Download != nil:
		return fetch.Download(ctx, fetch.DefaultClient, root, *stage.Download, freeBytes(d.Run.DataPath))

	case stage.Steamcmd != nil:
		runscript, err := stage.Steamcmd.Runscript(os.Getenv(envSteamUser), os.Getenv(envSteamPass))
		if err != nil {
			if stage.Steamcmd.Login == cartridge.LoginHost {
				return fmt.Errorf("this game needs a Steam login: set %s and %s (an account without Steam Guard prompts that owns the game)", envSteamUser, envSteamPass)
			}
			return err
		}
		if err := writeFileAtomic(root, runscriptFile, []byte(runscript), 0o600); err != nil {
			return err
		}
		defer root.Remove(runscriptFile)
		if stage.Steamcmd.Login == cartridge.LoginHost {
			// The game process has the uid of the runner and can write the data directory: steamcmd of a host login must
			// not run from a copy that an earlier game process could have replaced, and its token cache must not stay.
			for _, dir := range []string{steamcmdDir, steamHomeDir} {
				if err := root.RemoveAll(dir); err != nil {
					return err
				}
				defer root.RemoveAll(dir)
			}
		}
		env := stage.Env
		env["HOME"] = path.Join(d.Run.DataPath, steamHomeDir)
		// The steamcmd wrapper of the image runs steamcmd from a writable copy; it is kept in the data directory.
		env["IPS_STEAMCMD_RUNTIME"] = path.Join(d.Run.DataPath, steamcmdDir)
		if err := root.MkdirAll(steamHomeDir, 0o700); err != nil {
			return err
		}
		return runProcess([]string{steamcmdBinary, stage.Command[1]}, path.Join(d.Run.DataPath, runscriptFile), stage.WorkingDir, withSteamcmd(env))

	default:
		return runProcess(stage.Command, "", stage.WorkingDir, withSteamcmd(stage.Env))
	}
}

// runProcess runs an install process; extra is appended to the command.
func runProcess(command []string, extra string, dir string, env map[string]string) error {
	if extra != "" {
		command = append(command, extra)
	}
	code, err := supervise(process{Command: command, Dir: dir, Env: childEnv(env)})
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s exited with code %d", command[0], code)
	}
	return nil
}

// childEnv returns the environment of a child process: the container environment without the Steam credentials,
// overlaid by the rendered environment.
func childEnv(rendered map[string]string) []string {
	env := map[string]string{}
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		if name != envSteamUser && name != envSteamPass && name != envCurseForge {
			env[name] = value
		}
	}
	for name, value := range rendered {
		env[name] = value
	}
	out := make([]string, 0, len(env))
	for name, value := range env {
		out = append(out, name+"="+value)
	}
	slices.Sort(out)
	return out
}

func readBaseCommand() ([]string, error) {
	data, err := os.ReadFile(BaseCommandPath)
	if err != nil {
		return nil, fmt.Errorf("the definition has no command and the image no base command: %w", err)
	}
	var command []string
	if err := json.Unmarshal(data, &command); err != nil || len(command) == 0 {
		return nil, fmt.Errorf("invalid %s", BaseCommandPath)
	}
	return command, nil
}

func envBool(name string, fallback bool) (bool, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", name, value)
	}
	return parsed, nil
}

// cpuThreads reads the CPU limit of the container (cgroup v2 cpu.max), else the number of CPUs.
func cpuThreads() float64 {
	if data, err := os.ReadFile("/sys/fs/cgroup/cpu.max"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) == 2 && fields[0] != "max" {
			quota, err1 := strconv.ParseFloat(fields[0], 64)
			period, err2 := strconv.ParseFloat(fields[1], 64)
			if err1 == nil && err2 == nil && period > 0 {
				return quota / period
			}
		}
	}
	return float64(runtime.NumCPU())
}

// ramMB reads the memory limit of the container (cgroup v2 memory.max), else the memory of the machine.
func ramMB() int {
	if data, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if limit, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64); err == nil {
			return int(limit >> 20)
		}
	}
	var info syscall.Sysinfo_t
	if syscall.Sysinfo(&info) == nil {
		return int(uint64(info.Totalram) * uint64(info.Unit) >> 20)
	}
	return 4096
}

func diskGB(dir string) int {
	var stat syscall.Statfs_t
	if syscall.Statfs(dir, &stat) != nil {
		return 0
	}
	return int(stat.Blocks * uint64(stat.Bsize) >> 30)
}

func freeBytes(dir string) int64 {
	var stat syscall.Statfs_t
	if syscall.Statfs(dir, &stat) != nil {
		return 0
	}
	return int64(stat.Bavail * uint64(stat.Bsize))
}

// steamcmd of the game image (steamcmd games only): copied from the installer image into its own directory, so
// that the files of the base image stay untouched.
const (
	steamcmdImageDir = "/opt/cartridge/steamcmd"
	steamcmdBinDir   = "/opt/cartridge/bin"
	steamcmdBinary   = steamcmdBinDir + "/steamcmd"
)

// withSteamcmd adds steamcmd of the image to the environment of an install process (STEAMCMD_DIR for the wrapper,
// PATH for script stages that call steamcmd).
func withSteamcmd(env map[string]string) map[string]string {
	if _, err := os.Stat(steamcmdBinary); err != nil {
		return env
	}
	env["STEAMCMD_DIR"] = steamcmdImageDir
	env["PATH"] = steamcmdBinDir + ":" + os.Getenv("PATH")
	return env
}

// variantTags lists the image tags of the variants (value=tag).
func variantTags(d *cartridge.Definition) string {
	if d.Build == nil {
		return ""
	}
	var tags []string
	for _, target := range cartridge.BuildTargets(d) {
		tags = append(tags, target.Variant+": "+target.Tag)
	}
	return strings.Join(tags, ", ")
}

// stoppedCode is the exit code after a stop before the game process ran (128 + SIGTERM).
const stoppedCode = 143
