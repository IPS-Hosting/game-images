//go:build !linux

package runner

import (
	"errors"
	"log/slog"
)

// ErrUnsupported is returned on other systems than Linux: the runner only runs inside Linux
// containers.
var ErrUnsupported = errors.New("the runner only runs inside Linux containers")

// Init is `cartridge init <plan>`; see the Linux implementation.
func Init(string, *slog.Logger) (int, error) { return 0, ErrUnsupported }

// Hooks is `cartridge hooks <plan>`; see the Linux implementation.
func Hooks(string, *slog.Logger) error { return ErrUnsupported }

// Run is `cartridge run`; see the Linux implementation.
func Run(*slog.Logger) (int, error) { return 0, ErrUnsupported }

// SnapshotEnv is `cartridge snapshot-env <file>`; see the Linux implementation.
func SnapshotEnv(string) error { return ErrUnsupported }
