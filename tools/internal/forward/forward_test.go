package forward

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestTargetAllowsOnlyLoopback(t *testing.T) {
	allowed := map[[2]string]string{
		{"127.0.0.1", "22"}:        "127.0.0.1:22",
		{"127.1.2.3", "65535"}:     "127.1.2.3:65535",
		{"localhost", "8080"}:      "127.0.0.1:8080",
		{"LocalHost", "1"}:         "127.0.0.1:1",
		{"::1", "3000"}:            "[::1]:3000",
		{"::ffff:127.0.0.1", "80"}: "127.0.0.1:80",
	}
	for in, want := range allowed {
		got, err := Target(in[0], in[1])
		if err != nil || got != want {
			t.Errorf("Target(%q, %q) = %q, %v; want %q", in[0], in[1], got, err, want)
		}
	}
	rejected := [][2]string{
		// Not loopback: other hosts, the addresses of the machine, names that need a lookup.
		{"0.0.0.0", "22"}, {"::", "22"}, {"10.0.0.1", "22"}, {"192.168.1.1", "22"}, {"8.8.8.8", "53"},
		{"::ffff:10.0.0.1", "22"}, {"169.254.169.254", "80"}, {"example.com", "80"}, {"localhost.", "80"},
		{"localhost.example.com", "80"}, {"", "80"}, {"[::1]", "80"}, {"::1%lo", "80"}, {"0x7f.0.0.1", "80"},
		{"2130706433", "80"}, {"127.0.0.1:22", "22"},
		// Not a port.
		{"127.0.0.1", "0"}, {"127.0.0.1", "65536"}, {"127.0.0.1", "-1"}, {"127.0.0.1", "+22"}, {"127.0.0.1", "022"},
		{"127.0.0.1", ""}, {"127.0.0.1", "ssh"}, {"127.0.0.1", " 22"},
	}
	for _, in := range rejected {
		if got, err := Target(in[0], in[1]); err == nil {
			t.Errorf("Target(%q, %q) = %q, want an error", in[0], in[1], got)
		}
	}
}

// listen starts a TCP server on the loopback address that answers every connection with handle.
func listen(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				handle(conn)
			}()
		}
	}()
	return listener.Addr().String()
}

// After the end of the input, the peer reads EOF and the relay still gets the whole answer.
func TestRelayHalfClosesAndReadsTheAnswer(t *testing.T) {
	addr := listen(t, func(conn net.Conn) {
		request, _ := io.ReadAll(conn) // until the relay closes its write side
		_, _ = conn.Write(bytes.ToUpper(request))
	})
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var out bytes.Buffer
	if err := Relay(conn, strings.NewReader("hello relay"), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "HELLO RELAY" {
		t.Fatalf("answer %q", out.String())
	}
}

// When the peer closes, the relay ends even though its input is still open.
func TestRelayEndsWhenThePeerCloses(t *testing.T) {
	addr := listen(t, func(conn net.Conn) { _, _ = conn.Write([]byte("bye")) })
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	in, _ := io.Pipe() // never written, never closed
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- Relay(conn, in, &out) }()
	select {
	case err := <-done:
		if err != nil || out.String() != "bye" {
			t.Fatalf("relay: %q, %v", out.String(), err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the relay did not end after the peer closed")
	}
}

// A peer that keeps a half-closed connection open and stays silent does not keep the relay running forever.
func TestRelayEndsWhenAHalfClosedPeerStaysSilent(t *testing.T) {
	old := HalfClosedIdleTimeout
	HalfClosedIdleTimeout = 200 * time.Millisecond
	t.Cleanup(func() { HalfClosedIdleTimeout = old })

	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	addr := listen(t, func(conn net.Conn) {
		_, _ = io.ReadAll(conn)
		_, _ = conn.Write([]byte("partial"))
		<-release // never closes while the relay runs
	})
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- Relay(conn, strings.NewReader("request"), &out) }()
	select {
	case err := <-done:
		if err != nil || out.String() != "partial" {
			t.Fatalf("relay: %q, %v", out.String(), err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the relay did not end after the idle timeout")
	}
}
