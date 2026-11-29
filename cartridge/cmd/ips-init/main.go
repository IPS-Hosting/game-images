// Command ips-init is the init process of game containers that run with the generic game engine.
// See package ipsinit.
package main

import (
	"os"

	"github.com/ips-hosting/game-images/cartridge/ipsinit"
)

func main() {
	os.Exit(ipsinit.Main(os.Args[1:]))
}
