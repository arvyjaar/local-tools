package internal

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the actual lint configuration without introducing invalid imports
// into the project or requiring golangci-lint for ordinary Go tests.
func TestDepguard(t *testing.T) {
	if os.Getenv("CHECK_DEPGUARD") != "1" {
		t.Skip("run make check-architecture")
	}

	dir := t.TempDir()
	write := func(name, contents string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	config, err := os.ReadFile("../.golangci.yml")
	if err != nil {
		t.Fatal(err)
	}
	write(".golangci.yml", string(config))
	write("go.mod", "module local-tools\n\ngo 1.27\n\nrequire github.com/rs/zerolog v0.0.0\nreplace github.com/rs/zerolog => ./zerolog\n")
	write("zerolog/go.mod", "module github.com/rs/zerolog\n")
	write("zerolog/stub.go", "package zerolog\n")
	for _, pkg := range []string{"docker/out/engine", "s3/out/store", "docker/in/api", "docker/app", "s3/app", "extra/app", "extra/in/api", "common"} {
		write("internal/"+pkg+"/stub.go", "package fixture\n")
	}

	// Each source file has one forbidden import. Keep the fixture graph acyclic.
	bad := map[string]string{
		"docker/app/logger.go":        "github.com/rs/zerolog",
		"s3/out/store/logger.go":      "github.com/rs/zerolog",
		"s3/in/web/other_view.go":     "github.com/rs/zerolog",
		"ui/helper.go":                "github.com/rs/zerolog",
		"docker/in/web/old.go":        "log/slog",
		"ui/http_view.go":             "context",
		"s3/in/web/log_view.go":       "log",
		"docker/app/nested/http.go":   "net/http",
		"docker/app/nested/server.go": "local-tools/internal/server",
		"docker/out/client/logger.go": "log/slog",
		"extra/app/shared.go":         "local-tools/internal/common",
		"docker/in/web/cross.go":      "local-tools/internal/s3/app",
		"s3/in/web/cross_test.go":     "local-tools/internal/docker/app",
		"ui/shared.go":                "local-tools/internal/docker/app",
		"server/shared.go":            "local-tools/internal/s3/app",
		"docker/app/http.go":          "net/http",
		"s3/app/html.go":              "html/template",
		"docker/app/text.go":          "text/template",
		"docker/app/input.go":         "local-tools/internal/docker/in/api",
		"s3/app/shared.go":            "local-tools/internal/common",
		"s3/app/ui.go":                "local-tools/internal/ui",
		"docker/in/web/output.go":     "local-tools/internal/docker/out/engine",
		"docker/out/client/input.go":  "local-tools/internal/docker/in/api",
		"docker/in/web/view.go":       "log/slog",
		"s3/in/web/page_view.go":      "net/http",
		"s3/in/web/files_view.go":     "os",
		"ui/renderer.go":              "net/http",
		"docker/app/log.go":           "log/slog",
		"s3/out/store/log.go":         "log",
		"extra/app/input.go":          "local-tools/internal/extra/in/api",
		"extra/out/client/input.go":   "local-tools/internal/extra/in/api",
		"extra/in/web/cross.go":       "local-tools/internal/docker/app",
		"docker/in/web/extra.go":      "local-tools/internal/extra/app",
		"server/extra.go":             "local-tools/internal/extra/app",
	}
	for path, dep := range bad {
		write("internal/"+path, fmt.Sprintf("package fixture\nimport _ %q\n", dep))
	}
	write("internal/docker/in/web/wiring_test.go", "package fixture\nimport _ \"local-tools/internal/docker/out/engine\"\n")
	write("internal/docker/in/web/handler.go", "package fixture\nimport _ \"github.com/rs/zerolog\"\n")

	cmd := exec.Command("golangci-lint", "run", "--enable-only=depguard", "--output.text.colors=false", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("expected lint findings, got %v\n%s", err, output)
	}
	report := string(output)
	for path, dep := range bad {
		if !strings.Contains(report, "internal/"+path+":2:") {
			t.Errorf("depguard missed %s importing %s", path, dep)
		}
	}
	if strings.Count(report, "(depguard)") != len(bad) || t.Failed() {
		t.Fatalf("expected exactly %d violations\n%s", len(bad), report)
	}
}
