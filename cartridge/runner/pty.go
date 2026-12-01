//go:build linux

package runner

import (
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

// openPty opens a new pseudo terminal and returns its master and its slave (terminal). The slave is the stdin of a game
// whose stop command goes to stdin (SPEC §12): some servers read their console only from a terminal and print nothing
// while stdin is a pipe (srcds), others read a line only up to a carriage return (Rust). The terminal is in the default
// (canonical) mode, so a carriage return ends a line for both kinds.
func openPty() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	var unlock int32
	if err := ioctl(master, syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		master.Close()
		return nil, nil, fmt.Errorf("unlockpt: %w", err)
	}
	var number uint32
	if err := ioctl(master, syscall.TIOCGPTN, uintptr(unsafe.Pointer(&number))); err != nil {
		master.Close()
		return nil, nil, fmt.Errorf("ptsname: %w", err)
	}
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		master.Close()
		return nil, nil, err
	}
	return master, slave, nil
}

func ioctl(file *os.File, request, argument uintptr) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var errno syscall.Errno
	if err := conn.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, request, argument)
	}); err != nil {
		return err
	}
	if errno != 0 {
		return errno
	}
	return nil
}

// enterWriter writes console input to the master of a pseudo terminal and turns every line feed into a carriage return,
// the Enter key of a terminal: the terminal hands it to a game in canonical mode as a line feed (ICRNL), a game that
// reads the terminal raw gets the carriage return it waits for.
type enterWriter struct{ w io.Writer }

func (e enterWriter) Write(p []byte) (int, error) {
	converted := make([]byte, len(p))
	for i, b := range p {
		if b == '\n' {
			b = '\r'
		}
		converted[i] = b
	}
	if _, err := e.w.Write(converted); err != nil {
		return 0, err
	}
	return len(p), nil
}
