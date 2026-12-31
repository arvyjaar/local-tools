package server

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// AlreadyRunning says that another process of the app holds the lock.
type AlreadyRunning struct {
	URL string // where it serves; empty while it is still starting
}

func (e AlreadyRunning) Error() string {
	if e.URL == "" {
		return "already running"
	}

	return "already running at " + e.URL
}

// addressTimeout is how long to wait for the address of a process that is just starting.
const addressTimeout = 2 * time.Second

// Lock is held by the one process that runs. The kernel releases it when the process ends, also after
// a crash, so unlike a file with a process id it cannot be left behind.
// The zero Lock locks nothing.
type Lock struct{ file *os.File }

// AcquireLock takes the lock on the file at path, or returns AlreadyRunning.
func AcquireLock(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		url := waitForAddress(file)
		_ = file.Close()

		return nil, AlreadyRunning{URL: url}
	}

	if err == nil {
		err = file.Truncate(0) // the address of an earlier process
	}

	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("lock: %w", err)
	}

	return &Lock{file}, nil
}

// Announce tells processes that find the lock taken where this one serves.
func (l *Lock) Announce(url string) error {
	if l.file == nil {
		return nil
	}

	_, err := l.file.WriteAt([]byte(url+"\n"), 0)

	return err
}

func (l *Lock) Release() { _ = l.file.Close() }

func waitForAddress(file *os.File) string {
	for deadline := time.Now().Add(addressTimeout); ; time.Sleep(50 * time.Millisecond) {
		data, _ := io.ReadAll(io.NewSectionReader(file, 0, 1024))
		if url, complete := strings.CutSuffix(string(data), "\n"); complete {
			return url
		}

		if time.Now().After(deadline) {
			return ""
		}
	}
}
