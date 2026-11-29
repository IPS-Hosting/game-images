//go:build !linux

package ipsinit

import (
	"fmt"
	"os"
)

// Main is the entry point of the ips-init binary. ips-init only runs inside Linux containers.
func Main(_ []string) int {
	fmt.Fprintln(os.Stderr, "ips-init only runs inside Linux containers")
	return 1
}
