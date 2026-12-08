// ips-forward relays its stdin and stdout to a TCP connection on the loopback address:
//
//	ips-forward tcp <host> <port>
//
// ipsd runs it as an exec in the workspace container of a game server for an SSH direct-tcpip channel (port
// forwarding of VS Code Remote-SSH and ssh -L). Only loopback hosts are accepted (127.0.0.0/8, ::1, localhost).
//
// Exit codes: 0 when the peer closed the connection, 1 when the connection failed, 2 for invalid arguments.
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/ips-hosting/game-images/tools/internal/forward"
)

// dialTimeout bounds the connect, e.g. to a port that drops packets.
const dialTimeout = 10 * time.Second

const usage = "usage: ips-forward tcp <host> <port>   (host: 127.0.0.0/8, ::1 or localhost)"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) int {
	if len(args) != 3 || args[0] != "tcp" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	target, err := forward.Target(args[1], args[2])
	if err != nil {
		fmt.Fprintln(stderr, "ips-forward: "+err.Error())
		return 2
	}
	conn, err := net.DialTimeout("tcp", target, dialTimeout)
	if err != nil {
		fmt.Fprintln(stderr, "ips-forward: "+err.Error())
		return 1
	}
	defer conn.Close()
	if err := forward.Relay(conn, stdin, stdout); err != nil {
		fmt.Fprintln(stderr, "ips-forward: "+err.Error())
		return 1
	}
	return 0
}
