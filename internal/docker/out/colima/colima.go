// Package colima runs the colima command, which manages the virtual machine Docker runs in.
package colima

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ErrNotInstalled: there is no colima command on this Mac.
var ErrNotInstalled = errors.New("the colima command was not found")

const (
	queryTimeout = 15 * time.Second
	killDelay    = time.Second // how long to wait for output of programs that a stopped colima left behind
)

// Size of the virtual machine; memory and disk in bytes.
type Size struct {
	CPUs   int
	Memory int64
	Disk   int64
}

type Status struct {
	Exists  bool // false before Colima was started for the first time
	Running bool
	Size    Size // while stopped, the size it will start with
}

// Usage of memory and disk inside the virtual machine, in bytes.
type Usage struct {
	MemoryUsed, MemoryTotal int64
	DiskUsed, DiskTotal     int64
}

type Client struct {
	profile string
	home    string // Colima's folder
	command string // "" when not installed
}

// New returns a client for a Colima profile; "" is the default one.
func New(profile string) *Client {
	if profile == "" {
		profile = "default"
	}

	home := folder()

	// Without a terminal, e.g. started at login, PATH lacks the Homebrew folders.
	for _, name := range []string{"colima", "/opt/homebrew/bin/colima", "/usr/local/bin/colima"} {
		if path, err := exec.LookPath(name); err == nil {
			return &Client{profile: profile, home: home, command: path}
		}
	}

	return &Client{profile: profile, home: home}
}

// folder returns Colima's folder, chosen as Colima does: ~/.colima wins over XDG_CONFIG_HOME when it
// exists.
func folder() string {
	if home := os.Getenv("COLIMA_HOME"); home != "" {
		return home
	}

	user, _ := os.UserHomeDir()
	home := filepath.Join(user, ".colima")

	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		if _, err := os.Stat(home); err != nil {
			return filepath.Join(xdg, "colima")
		}
	}

	return home
}

// environ is the environment for colima, which finds limactl and docker through PATH. They are
// installed next to it, in a folder that PATH may lack (see New).
func (c *Client) environ() []string {
	return append(os.Environ(), "PATH="+os.Getenv("PATH")+string(os.PathListSeparator)+filepath.Dir(c.command))
}

func (c *Client) Profile() string { return c.profile }

// Socket is where Docker answers while this profile runs.
func (c *Client) Socket() string { return filepath.Join(c.home, c.profile, "docker.sock") }

func (c *Client) ConfigFile() string { return filepath.Join(c.home, c.profile, "colima.yaml") }

func (c *Client) query(ctx context.Context, args ...string) ([]byte, error) {
	if c.command == "" {
		return nil, ErrNotInstalled
	}

	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.command, args...)
	cmd.Env = c.environ()
	cmd.WaitDelay = killDelay // the ssh it started keeps the output open, also after the timeout

	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("colima %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
		}

		return nil, fmt.Errorf("colima %s: %w", args[0], err)
	}

	return out, nil
}

// Version reads the host CLI version even when the VM is stopped.
func (c *Client) Version(ctx context.Context) (string, error) {
	out, err := c.query(ctx, "--version")
	if err != nil {
		return "", err
	}
	version, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "colima version ")
	if !ok || version == "" {
		return "", errors.New("unexpected colima version output")
	}
	return version, nil
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	out, err := c.query(ctx, "list", "--json")
	if err != nil {
		return Status{}, err
	}

	for line := range bytes.Lines(out) { // one JSON object per profile
		var vm struct {
			Name, Status string
			CPUs         int
			Memory, Disk int64
		}

		if err = json.Unmarshal(line, &vm); err != nil {
			return Status{}, fmt.Errorf("read colima's list: %w", err)
		}

		if vm.Name == c.profile {
			return Status{Exists: true, Running: vm.Status == "Running", Size: Size{vm.CPUs, vm.Memory, vm.Disk}}, nil
		}
	}

	return Status{}, nil
}

// ConfiguredSize reads the size from the profile's configuration file, which applies from the next
// start on. Values missing there are 0.
func (c *Client) ConfiguredSize() (Size, error) {
	data, err := os.ReadFile(c.ConfigFile())
	if err != nil {
		return Size{}, err
	}

	var size Size

	for line := range strings.Lines(string(data)) { // the three settings are plain top-level numbers
		key, value, _ := strings.Cut(line, ":")
		value, _, _ = strings.Cut(value, "#")

		n, err := strconv.ParseFloat(strings.TrimSpace(value), 64) // memory may be a fraction
		if err != nil {
			continue
		}

		switch key {
		case "cpu":
			size.CPUs = int(n)
		case "memory":
			size.Memory = int64(n * (1 << 30))
		case "disk":
			size.Disk = int64(n * (1 << 30))
		}
	}

	return size, nil
}

// Usage asks the running virtual machine how full its memory and Docker's disk are.
func (c *Client) Usage(ctx context.Context) (Usage, error) {
	out, err := c.query(ctx, "ssh", "--profile", c.profile, "--", "sh", "-c",
		"free -b | sed -n 2p; df -B1 --output=size,used /var/lib/docker | tail -1")
	if err != nil {
		return Usage{}, err
	}

	var (
		u    Usage
		word string
	)

	if _, err = fmt.Sscan(string(out), &word, &u.MemoryTotal, &u.MemoryUsed); err == nil {
		_, disk, _ := strings.Cut(string(out), "\n")
		_, err = fmt.Sscan(disk, &u.DiskTotal, &u.DiskUsed)
	}

	if err != nil {
		return Usage{}, fmt.Errorf("read usage from %q: %w", out, err)
	}

	return u, nil
}

// Run executes "start", "stop" or "restart" and returns when it is done, which can take minutes. The
// error contains the last lines of output. The command survives Ctrl-C in the app's terminal and the
// end of the app: an interrupted start leaves a half-started machine behind.
func (c *Client) Run(action string) error {
	if c.command == "" {
		return ErrNotInstalled
	}

	// Not a pipe: that would break when the app ends, and stop colima at its next line of output.
	output, err := os.CreateTemp("", "colima-*.log")
	if err != nil {
		return fmt.Errorf("colima %s: %w", action, err)
	}
	defer func() { _ = output.Close() }()

	_ = os.Remove(output.Name()) // the open file stays usable, and nothing is left behind

	cmd := exec.Command(c.command, action, "--profile", c.profile)
	cmd.Env = c.environ()
	cmd.Stdout, cmd.Stderr = output, output
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err = cmd.Run(); err != nil {
		_, _ = output.Seek(0, io.SeekStart)
		text, _ := io.ReadAll(output)

		return fmt.Errorf("colima %s failed: %w\n%s", action, err, lastLines(string(text), 8))
	}

	return nil
}

func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")

	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}
