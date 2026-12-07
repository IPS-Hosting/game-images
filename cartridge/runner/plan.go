// Package runner runs a game inside its container: it is the init process of every game
// container, started as `cartridge init` by a driver or as `cartridge run` in a standalone
// image.
//
// With a driver (ipsd), the driver renders the start plan on the host (cartridge.Render) and
// hands the parts that touch the data directory to the runner as a JSON file (Plan). The
// runner runs inside the container as the unprivileged container user:
//   - it applies the managed config files and the file hooks inside the data directory,
//     confined by os.Root, so that symlinks created by the game server can never redirect a
//     write to the host;
//   - it starts the game process and acts as PID 1 or, in a pod whose PID 1 is the infra
//     container, as a subreaper: it forwards signals, reaps zombies and exits with the exit code
//     of the game process.
//
// In a game image (Run), the runner is the driver itself: it reads the settings from the
// environment, installs the game and its mods, renders the plan and runs it (SPEC §16).
//
// The images stay dumb: no image needs its own entrypoint logic.
package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
)

// MountDir is the directory inside the container where the driver mounts the cartridge binary and the plan.
const MountDir = "/ips"

// BinaryPath is the path of the cartridge binary inside the container.
const BinaryPath = MountDir + "/cartridge"

// PlanPath is the path of the plan inside the container.
const PlanPath = MountDir + "/plan.json"

// maxPlanSize limits the plan file. Plans are small; the limit only guards against a broken file.
const maxPlanSize = 8 << 20

// Plan is the part of a start or install plan that the runner executes.
type Plan struct {
	// DataPath is the absolute path of the data directory inside the container. All file operations are relative to it.
	DataPath string `json:"dataPath"`
	// WorkingDir is the absolute working directory of the command (DataPath or below).
	WorkingDir string `json:"workingDir,omitempty"`
	// Command is the argv of the game process. Empty for plans that only apply file operations.
	Command []string `json:"command,omitempty"`
	// Config are the managed config file operations, applied after the hooks (SPEC §10.1).
	Config []cartridge.PlanConfigFile `json:"config,omitempty"`
	// Hooks are the file hook operations (pre-start or post-install), applied in order.
	Hooks []cartridge.PlanHookOp `json:"hooks,omitempty"`
	// Mods are the Steam Workshop mods of the start plan whose items the driver has downloaded (PlanMods.Stage): the
	// runner links them before the hooks. Mods of other providers are installed by the driver.
	Mods []cartridge.PlanMods `json:"mods,omitempty"`
	// Stop is the graceful stop of the definition (SPEC §12): the runner turns the first SIGTERM or SIGINT into it and
	// kills the game after Stop.TimeoutSeconds. Nil forwards every signal unchanged (post-install hooks).
	Stop *cartridge.Stop `json:"stop,omitempty"`
	// Console is the console of the start plan. With rcon, the stop command goes over RCON.
	Console *cartridge.PlanConsole `json:"console,omitempty"`
}

// StartPlan returns the plan of the runner for a start plan: every driver starts the runner with it. command is the
// argv of the game (the command of the start plan, or the base command of the image when it has none).
//
// Mods holds the Steam Workshop entries without their download stage: the driver downloads the items before the
// start (lifecycle.DownloadWorkshop), the runner links them. CurseForge mods are installed by the driver.
func StartPlan(plan *cartridge.StartPlan, command []string) *Plan {
	stop := plan.Stop
	console := plan.Console
	var workshop []cartridge.PlanMods
	for _, mods := range plan.Mods {
		if mods.Provider == cartridge.ModProviderSteamWorkshop {
			mods.Stage = nil
			workshop = append(workshop, mods)
		}
	}
	return &Plan{
		DataPath: plan.DataPath, WorkingDir: plan.WorkingDir, Command: command,
		Config: plan.Config, Hooks: plan.PreStart, Mods: workshop, Stop: &stop, Console: &console,
	}
}

// ReadPlan reads and checks a plan file.
func ReadPlan(file string) (*Plan, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var plan Plan
	decoder := json.NewDecoder(&limitedReader{r: f, n: maxPlanSize})
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return nil, fmt.Errorf("invalid plan: %w", err)
	}
	if err := plan.Check(); err != nil {
		return nil, err
	}
	return &plan, nil
}

// Check validates the paths of the plan.
func (p *Plan) Check() error {
	if !path.IsAbs(p.DataPath) || path.Clean(p.DataPath) != p.DataPath || p.DataPath == "/" {
		return fmt.Errorf("invalid data path %q", p.DataPath)
	}
	if p.WorkingDir != "" {
		if _, err := p.relativeWorkingDir(); err != nil {
			return err
		}
	}
	return nil
}

// relativeWorkingDir returns the working directory relative to the data directory.
func (p *Plan) relativeWorkingDir() (string, error) {
	if p.WorkingDir == "" || p.WorkingDir == p.DataPath {
		return ".", nil
	}
	rel, ok := strings.CutPrefix(p.WorkingDir, p.DataPath+"/")
	if !ok || path.Clean(p.WorkingDir) != p.WorkingDir {
		return "", fmt.Errorf("working directory %q is not inside the data path %q", p.WorkingDir, p.DataPath)
	}
	return cartridge.CheckRelativePath(rel)
}

type limitedReader struct {
	r interface{ Read([]byte) (int, error) }
	n int64
}

func (l *limitedReader) Read(b []byte) (int, error) {
	if l.n <= 0 {
		return 0, fmt.Errorf("plan is larger than %d bytes", maxPlanSize)
	}
	if int64(len(b)) > l.n {
		b = b[:l.n]
	}
	n, err := l.r.Read(b)
	l.n -= int64(n)
	return n, err
}
