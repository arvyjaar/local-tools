// Local Tools serves a web UI for local development tools; see README.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	docker "local-tools/internal/docker/in/web"
	s3 "local-tools/internal/s3/in/web"
	"local-tools/internal/server"
	"local-tools/internal/ui"

	"github.com/rs/zerolog"
)

func main() {
	log := zerolog.New(os.Stdout).With().Timestamp().Logger()

	err := run(log)

	var running server.AlreadyRunning
	if errors.As(err, &running) { // the Mac app reads the address from this line
		log.Error().Str("url", running.URL).Msg("already running")
		os.Exit(1)
	}

	if err != nil {
		log.Error().Err(err).Msg("fatal")
		os.Exit(1)
	}
}

func run(log zerolog.Logger) error {
	port, err := server.ParsePort(os.Getenv("HTTP_PORT"))
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lock, err := acquireLock(os.Getenv)
	if err != nil {
		return err
	}
	defer lock.Release()

	listener, err := server.Listen(port)
	if err != nil {
		return err
	}

	handler, err := newHandler(ctx, log, os.Getenv)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("http://localhost:%d", port)
	if err = lock.Announce(url); err != nil {
		return err
	}

	log.Info().Str("url", url).Msg("listening")

	return server.Serve(ctx, listener, handler)
}

// acquireLock ensures that only one process of the app runs, also with different ports: two of them could
// start and stop Colima at the same time. ALLOW_SECOND_INSTANCE turns that off.
func acquireLock(getenv func(string) string) (*server.Lock, error) {
	if getenv("ALLOW_SECOND_INSTANCE") == "true" {
		return &server.Lock{}, nil
	}

	folder, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}

	return server.AcquireLock(filepath.Join(folder, "Local Tools", "running"))
}

// newHandler puts the sections together. The first one is the start page.
func newHandler(ctx context.Context, log zerolog.Logger, getenv func(string) string) (http.Handler, error) {
	shell := ui.NewShell(log, docker.Section, s3.Section)

	mux := http.NewServeMux()
	shell.Mount(mux, s3.Section)

	if err := mountS3(ctx, mux, shell, log, getenv); err != nil {
		return nil, err
	}

	if err := mountDocker(mux, shell, log, getenv); err != nil {
		return nil, err
	}

	return server.Protect(mux), nil
}
