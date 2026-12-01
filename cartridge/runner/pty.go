//go:build linux

package runner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

// openPty opens a new pseudo terminal and returns its master and its slave (terminal). The slave is the stdin of a game
// whose stop command goes to stdin (SPEC §12): some servers read their console only from a terminal and print nothing
// while stdin is a pipe (srcds). The terminal is in the default (canonical) mode, which turns the carriage return of
// Enter into a line feed (ICRNL). With enterCR the terminal keeps the carriage return: Rust ends a line only there.
func openPty(enterCR bool) (master, slave *os.File, err error) {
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
	if enterCR {
		var termios syscall.Termios
		err := ioctl(slave, syscall.TCGETS, uintptr(unsafe.Pointer(&termios)))
		if err == nil {
			termios.Iflag &^= syscall.ICRNL
			err = ioctl(slave, syscall.TCSETS, uintptr(unsafe.Pointer(&termios)))
		}
		if err != nil {
			slave.Close()
			master.Close()
			return nil, nil, fmt.Errorf("termios: %w", err)
		}
	}
	return master, slave, nil
}

// errNoTerminal means that the definition asks for a pipe as stdin (console.terminal: false).
var errNoTerminal = errors.New("console.terminal is false")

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
// the Enter key of a terminal: the terminal hands it to the game as a line feed (ICRNL), or as a carriage return when
// the game reads that (console.enter: cr, ICRNL off). With a pipe it is used for console.enter: cr only.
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
