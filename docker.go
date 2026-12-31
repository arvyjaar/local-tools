package main

import (
	"net/http"

	"local-tools/internal/docker/app"
	"local-tools/internal/docker/in/web"
	"local-tools/internal/docker/out/colima"
	"local-tools/internal/docker/out/engine"
	"local-tools/internal/ui"

	"github.com/rs/zerolog"
)

// mountDocker adds the Docker section to mux. Docker need not be running.
func mountDocker(mux *http.ServeMux, shell *ui.Shell, log zerolog.Logger, getenv func(string) string) error {
	machine := colima.New(getenv("COLIMA_PROFILE"))

	socket := getenv("DOCKER_SOCKET")
	if socket == "" {
		socket = machine.Socket()
	}

	application := app.NewApplication(engine.New(socket), machine)
	handler, err := web.New(application, shell, log)
	if err != nil {
		return err
	}

	handler.Mount(mux)
	log.Info().Str("socket", socket).Msg("Docker section ready")

	return nil
}
