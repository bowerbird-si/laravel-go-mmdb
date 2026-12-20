//go:build unix

package mmdb_test

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-mmdb"
)

// No writer ever opens the pipe, so a blocking open would wait forever.
func TestOpenRefusesNamedPipeWithoutBlocking(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "db.mmdb")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := mmdb.Open(fifo)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, mmdb.ErrInvalidDatabase) {
			t.Fatalf("expected ErrInvalidDatabase for a named pipe, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Open blocked on a named pipe that has no writer")
	}
}

func TestOpenRefusesDeviceFile(t *testing.T) {
	// /dev/null is a character device: opened for reading without blocking, but not a database.
	if _, err := mmdb.Open("/dev/null"); !errors.Is(err, mmdb.ErrInvalidDatabase) {
		t.Fatalf("expected ErrInvalidDatabase for a device file, got %v", err)
	}
}
