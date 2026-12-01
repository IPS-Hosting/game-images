package fetch

import (
	"fmt"
	"os"
)

// OpenRegular opens a regular file inside root for reading. The data directory is writable by the game, so a name
// may be a FIFO or a device: it is opened without blocking and refused unless it is a regular file.
func OpenRegular(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|nonblock, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, fmt.Errorf("%s is not a regular file", name)
	}
	return f, info, nil
}
