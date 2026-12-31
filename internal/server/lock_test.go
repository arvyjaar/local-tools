package server

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new folder", "running")

	first, err := AcquireLock(path)
	if err != nil {
		t.Fatal(err)
	}

	// The second one starts before the first one serves.
	time.AfterFunc(100*time.Millisecond, func() { _ = first.Announce("http://localhost:8084") })

	var running AlreadyRunning
	if _, err = AcquireLock(path); !errors.As(err, &running) || running.URL != "http://localhost:8084" {
		t.Fatalf("second: %v", err)
	}

	first.Release()

	third, err := AcquireLock(path)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	defer third.Release()

	if err = third.Announce("http://localhost:9"); err != nil {
		t.Fatal(err)
	}

	if _, err = AcquireLock(path); !errors.As(err, &running) || running.URL != "http://localhost:9" {
		t.Errorf("shorter address: %v", err)
	}
}
