// Package mac reads how busy and how full this Mac is, with the commands that come with macOS.
package mac

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const queryTimeout = 10 * time.Second

// Pressure is how short of memory macOS considers itself.
type Pressure int

const (
	PressureNormal   Pressure = 1
	PressureWarning  Pressure = 2
	PressureCritical Pressure = 4
)

// Usage of the whole Mac; memory and disk in bytes.
type Usage struct {
	CPUUsed                 int // percent of all cores, over one second
	MemoryUsed, MemoryTotal int64
	Pressure                Pressure
	DiskFree, DiskTotal     int64
}

// MemoryLeft includes file caches, which macOS gives up when programs need the memory.
func (u Usage) MemoryLeft() int64 { return u.MemoryTotal - u.MemoryUsed }

func (u Usage) DiskUsed() int64 { return u.DiskTotal - u.DiskFree }

func (u Usage) MemoryPercent() int { return percent(u.MemoryUsed, u.MemoryTotal) }

func (u Usage) DiskPercent() int { return percent(u.DiskUsed(), u.DiskTotal) }

// percent rounds to the nearest whole number.
func percent(used, total int64) int {
	if total <= 0 {
		return 0
	}

	return int((used*100 + total/2) / total)
}

// Read takes a second, over which it measures the CPU.
func Read(ctx context.Context) (Usage, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	var (
		u                   Usage
		cpu, memory, system string
		errs                [4]error
		wg                  sync.WaitGroup
	)

	// Full paths: without a terminal, PATH may lack /usr/sbin.
	wg.Go(func() { cpu, errs[0] = run(ctx, "/usr/sbin/iostat", "-n", "0", "-c", "2", "-w", "1") })
	wg.Go(func() { memory, errs[1] = run(ctx, "/usr/bin/vm_stat") })
	wg.Go(func() {
		system, errs[2] = run(ctx, "/usr/sbin/sysctl", "-n", "hw.memsize", "kern.memorystatus_vm_pressure_level")
	})
	wg.Go(func() { u.DiskFree, u.DiskTotal, errs[3] = disk("/") })
	wg.Wait()

	if err := errors.Join(errs[:]...); err != nil {
		return Usage{}, err
	}

	var err error
	if u.CPUUsed, err = parseCPU(cpu); err != nil {
		return Usage{}, err
	}

	if u.MemoryUsed, err = parseMemoryUsed(memory); err != nil {
		return Usage{}, err
	}

	if _, err = fmt.Sscan(system, &u.MemoryTotal, &u.Pressure); err != nil {
		return Usage{}, fmt.Errorf("read sysctl from %q: %w", system, err)
	}

	return u, nil
}

func run(ctx context.Context, command string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C") // decimal points, not commas

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", command, err)
	}

	return string(out), nil
}

// disk returns the space of the volume at path. All volumes of the startup disk share the free space.
func disk(path string) (free, total int64, err error) {
	var fs syscall.Statfs_t
	if err = syscall.Statfs(path, &fs); err != nil {
		return 0, 0, fmt.Errorf("disk space of %s: %w", path, err)
	}

	return int64(fs.Bavail) * int64(fs.Bsize), int64(fs.Blocks) * int64(fs.Bsize), nil
}

// parseCPU reads the last line of iostat: user, system and idle percent, then load averages. The line
// before it is the average since the Mac started.
func parseCPU(out string) (int, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")

	var user, system, idle int
	if _, err := fmt.Sscan(lines[len(lines)-1], &user, &system, &idle); err != nil {
		return 0, fmt.Errorf("read CPU use from %q: %w", out, err)
	}

	return min(max(100-idle, 0), 100), nil
}

// parseMemoryUsed adds up what Activity Monitor calls "Memory Used" from the output of vm_stat: memory
// of programs, wired and compressed memory.
func parseMemoryUsed(out string) (int64, error) {
	_, rest, _ := strings.Cut(out, "page size of ")
	size, _, _ := strings.Cut(rest, " ")

	pageSize, err := strconv.ParseInt(size, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("read page size from %q: %w", out, err)
	}

	pages := map[string]int64{}

	for line := range strings.Lines(out) {
		name, value, _ := strings.Cut(line, ":")
		if n, err := strconv.ParseInt(strings.Trim(value, " .\n"), 10, 64); err == nil {
			pages[name] = n
		}
	}

	var used int64

	for name, sign := range map[string]int64{
		"Anonymous pages": 1, "Pages purgeable": -1, "Pages wired down": 1, "Pages occupied by compressor": 1,
	} {
		n, ok := pages[name]
		if !ok {
			return 0, fmt.Errorf("vm_stat does not tell %q", name)
		}

		used += sign * n
	}

	return used * pageSize, nil
}
