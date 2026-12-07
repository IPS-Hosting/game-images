// Package forward is the stdio relay of ips-forward: ipsd runs `ips-forward tcp 127.0.0.1 <port>` as an exec in the
// workspace container of a game server to serve an SSH direct-tcpip channel. The workspace shares the network
// namespace of the pod, so the relay reaches the services of the game server on the loopback address without ipsd
// entering a namespace.
package forward

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Target returns the address (host:port) to dial for a host and a port. Only loopback addresses are allowed:
// 127.0.0.0/8, ::1 and the name localhost (127.0.0.1, without a lookup). The relay runs inside the network namespace
// of a game server; it must never be a way to other hosts or to the addresses of the machine (0.0.0.0 reaches them).
func Target(host string, port string) (string, error) {
	var addr netip.Addr
	if strings.EqualFold(host, "localhost") {
		addr = netip.AddrFrom4([4]byte{127, 0, 0, 1})
	} else {
		parsed, err := netip.ParseAddr(host)
		if err != nil || parsed.Zone() != "" || !parsed.Unmap().IsLoopback() {
			return "", fmt.Errorf("host %q is not a loopback address (127.0.0.0/8, ::1 or localhost)", host)
		}
		addr = parsed.Unmap()
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 || port != strconv.FormatUint(number, 10) {
		return "", fmt.Errorf("port %q is not a port number (1-65535)", port)
	}
	return netip.AddrPortFrom(addr, uint16(number)).String(), nil
}

// halfCloser is a connection whose write side can be closed on its own (TCP).
type halfCloser interface {
	CloseWrite() error
}

// Relay copies in to conn and conn to out until the peer closes the connection. When in ends, the write side of the
// connection is closed (the peer reads EOF) and the relay goes on reading the answer. It returns the error of the
// copy from the connection; the copy to the connection ends silently, its errors show on the read side.
func Relay(conn net.Conn, in io.Reader, out io.Writer) error {
	go func() {
		_, _ = io.Copy(conn, in)
		if closer, ok := conn.(halfCloser); ok {
			_ = closer.CloseWrite()
		}
	}()
	_, err := io.Copy(out, conn)
	return err
}
