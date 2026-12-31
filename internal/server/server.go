// Package server runs the app's HTTP server for this Mac only: it listens on the loopback interface
// and rejects requests that other websites cause the user's browser to send.
package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"syscall"
	"time"
)

// DefaultPort is used when HTTP_PORT is not set.
const DefaultPort = 8084

const dialTimeout = 500 * time.Millisecond

// ParsePort reads the HTTP_PORT setting; empty means DefaultPort.
func ParsePort(raw string) (int, error) {
	if raw == "" {
		return DefaultPort, nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("HTTP_PORT must be a number from 1 to 65535, got %q", raw)
	}

	return port, nil
}

// Listen opens port on 127.0.0.1. macOS allows that while another program listens on the same port
// on all interfaces, and "localhost" could then reach either one. So a port that already answers
// counts as in use.
func Listen(port int) (net.Listener, error) {
	for _, host := range []string{"127.0.0.1", "::1"} {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), dialTimeout)
		if err == nil {
			_ = conn.Close()

			return nil, portInUse(port)
		}
	}

	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, portInUse(port)
	}

	return listener, err
}

func portInUse(port int) error {
	return fmt.Errorf("port %d is already in use by another program; stop it or set HTTP_PORT to another port", port)
}

// Serve answers requests on listener until ctx is done, then lets running requests finish.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// No read/write timeouts: uploads and downloads of large files can take minutes.
	}

	finished := make(chan struct{})

	go func() {
		defer close(finished)

		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		_ = srv.Shutdown(shutdownCtx)
	}()

	if err := srv.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	<-finished // srv.Serve returns as soon as Shutdown begins, while requests still run

	return nil
}

// Protect rejects requests that did not come from the app's own pages. Listening on loopback does
// not stop a website open in the user's browser from sending requests here.
func Protect(next http.Handler) http.Handler {
	// Rejects POST, DELETE etc. sent by pages of another origin, which includes other localhost ports.
	sameOrigin := http.NewCrossOriginProtection().Handler(next)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Inside a website's frame, clicks that the user means for the website would land on the app's
		// buttons, and count as coming from its own page.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")

		// A website can point its own domain at 127.0.0.1; to the browser that is the same origin.
		if !localHost(r.Host) {
			http.Error(w, "this app only answers on localhost", http.StatusForbidden)

			return
		}

		sameOrigin.ServeHTTP(w, r)
	})
}

func localHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil { // no port
		host = hostport
	}

	switch host {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}

	return false
}
