// Package forward is the stdio relay of ips-forward: ipsd runs `ips-forward tcp 127.0.0.1 <port>` as an exec in the
// workspace container of a game server to serve an SSH direct-tcpip channel. The workspace shares the network
// namespace of the pod, so the relay reaches the services of the game server on the loopback address without ipsd
// entering a namespace.
package forward

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// HalfClosedIdleTimeout ends the relay when, after in has ended, the peer sends nothing for this long. A service that
// keeps a half-closed connection open would otherwise keep the relay (an exec in the workspace) running forever.
var HalfClosedIdleTimeout = 2 * time.Minute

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
// connection is closed (the peer reads EOF) and the relay goes on reading the answer until the peer closes or stays
// silent for HalfClosedIdleTimeout. It returns the error of the copy from the connection; the copy to the connection
// ends silently, its errors show on the read side.
func Relay(conn net.Conn, in io.Reader, out io.Writer) error {
	var halfClosed atomic.Bool
	go func() {
		_, _ = io.Copy(conn, in)
		if closer, ok := conn.(halfCloser); ok {
			_ = closer.CloseWrite()
		}
		halfClosed.Store(true)
		_ = conn.SetReadDeadline(time.Now().Add(HalfClosedIdleTimeout))
	}()
	buf := make([]byte, 32*1024)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			if halfClosed.Load() {
				_ = conn.SetReadDeadline(time.Now().Add(HalfClosedIdleTimeout))
			}
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if errors.Is(err, os.ErrDeadlineExceeded) && halfClosed.Load() {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
