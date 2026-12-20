//go:build unix

package mmdb

import (
	"os"
	"syscall"
)

// openInput opens path for reading without blocking. Opening a named pipe for reading
// otherwise waits until a writer connects; Open then refuses the pipe because it is not a
// regular file. The flag has no effect on regular files.
func openInput(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}
