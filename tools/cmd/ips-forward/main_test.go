package main

import (
	"bytes"
	"io"
	"net"
	"strings"
	"testing"
)

func TestRunRelaysToALoopbackPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		request, _ := io.ReadAll(conn)
		_, _ = conn.Write(append([]byte("echo: "), request...))
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())

	var stdout, stderr bytes.Buffer
	if code := run([]string{"tcp", "127.0.0.1", port}, strings.NewReader("ping"), &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, stderr.String())
	}
	if stdout.String() != "echo: ping" {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestRunRejectsInvalidArguments(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"tcp", "127.0.0.1"},
		{"udp", "127.0.0.1", "22"},
		{"tcp", "10.0.0.1", "22"},
		{"tcp", "0.0.0.0", "22"},
		{"tcp", "example.com", "443"},
		{"tcp", "127.0.0.1", "70000"},
		{"tcp", "127.0.0.1", "22", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, strings.NewReader(""), &stdout, &stderr); code != 2 || stderr.Len() == 0 || stdout.Len() != 0 {
			t.Errorf("run(%q) = %d, stderr %q, stdout %q; want 2 with a message", args, code, stderr.String(), stdout.String())
		}
	}
}

func TestRunFailsWhenNothingListens(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	listener.Close()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"tcp", "localhost", port}, strings.NewReader(""), &stdout, &stderr); code != 1 || stderr.Len() == 0 {
		t.Fatalf("exit code %d, stderr %q; want 1 with a message", code, stderr.String())
	}
}
