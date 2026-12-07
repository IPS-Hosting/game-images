// pause is PID 1 of the pod of a game server (image ipshosting/pause): the infra container that owns the network
// namespace and the PID namespace that the game and the workspace containers join. It collects every orphan of the
// namespace and exits with 0 on SIGTERM or SIGINT. Arguments are ignored.
package main

import "github.com/ips-hosting/game-images/tools/internal/reap"

func main() {
	reap.Loop(reap.Notify())
}
