// ips-workspace is the main process of the workspace container of a game server (image ipshosting/workspace):
//
//	ips-workspace hold
//
// It keeps the container running for the shells, commands and port forwards that ipsd runs in it as execs, collects
// exited children (it is PID 1 when the workspace runs outside a pod) and exits with 0 on SIGTERM or SIGINT. HOME is
// created when it does not exist yet: ipsd points it into the data directory of the game server.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/ips-hosting/game-images/tools/internal/reap"
)

const usage = "usage: ips-workspace hold"

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "hold" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	signals := reap.Notify()
	createHome(stderr)
	reap.Loop(signals)
	return 0
}

// createHome creates HOME (mode 0700) when it is missing. A failure is reported and does not stop the workspace:
// the shells then run without a writable HOME.
func createHome(stderr io.Writer) {
	home := os.Getenv("HOME")
	if home == "" || home == "/" {
		return
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		fmt.Fprintln(stderr, "ips-workspace: cannot create HOME: "+err.Error())
	}
}
