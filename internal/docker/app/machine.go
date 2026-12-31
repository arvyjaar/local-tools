package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"local-tools/internal/docker/out/colima"
	"local-tools/internal/docker/out/engine"
)

type MachineService struct {
	engine *engine.Client
	colima *colima.Client
	usage  *UsageService
	job    job
}

func NewMachineService(e *engine.Client, c *colima.Client, usage *UsageService) *MachineService {
	return &MachineService{engine: e, colima: c, usage: usage}
}

// Machine is the state of the Colima virtual machine.
type Machine struct {
	colima.Status
	ColimaVersion string
	Docker        engine.Version
	Profile       string
	ConfigFile    string
	Configured    colima.Size
	Outdated      bool   // it runs with another size than configured; a restart applies that
	Doing         string // "start", "stop" or "restart" while that runs
	Failed        bool   // of the last action
	Active        int    // running containers, which stop with it
	Unknown       bool   // Docker does not tell which containers run
	Clusters      []string
}

type MachineUsage = colima.Usage

// NotInstalled reports whether err means that there is no colima command.
func NotInstalled(err error) bool { return errors.Is(err, colima.ErrNotInstalled) }

// Status returns the state of the virtual machine. With an error it still tells which action runs:
// colima may fail to list a machine that is just being created or stopped.
func (s *MachineService) Status(ctx context.Context) (Machine, error) {
	m := Machine{Profile: s.colima.Profile(), ConfigFile: s.colima.ConfigFile()}
	m.Doing, m.Failed = s.job.state()

	var err error
	if m.Status, err = s.colima.Status(ctx); err != nil {
		return m, fmt.Errorf("read machine status: %w", err)
	}

	if m.Doing != "" {
		return m, nil
	}

	// Version details are optional. Keep controls available if either lookup fails.
	m.ColimaVersion, _ = s.colima.Version(ctx)
	if !m.Running {
		return m, nil
	}

	m.Docker, _ = s.engine.Version(ctx)

	if m.Configured, err = s.colima.ConfiguredSize(); err == nil {
		m.Outdated = differs(m.Size, m.Configured)
	}

	if snap, err := readSnapshot(ctx, s.engine, KindContainer); err != nil {
		m.Unknown = true
	} else {
		for _, c := range snap.Containers {
			if c.Active() {
				m.Active++
			}
		}

		m.Clusters = snap.clusters(Container.Active)
	}

	return m, nil
}

// differs ignores values the configuration file does not set, and a smaller disk: Colima cannot shrink
// it and ignores the setting.
func differs(running, configured colima.Size) bool {
	return configured.CPUs != 0 && configured.CPUs != running.CPUs ||
		configured.Memory != 0 && configured.Memory != running.Memory ||
		configured.Disk > running.Disk
}

func (s *MachineService) Usage(ctx context.Context) (MachineUsage, error) {
	return s.colima.Usage(ctx)
}

type MachineBusy struct{ Action string }

func (e MachineBusy) Error() string { return "machine busy: " + e.Action }

// Control begins to start, stop or restart Colima and returns immediately; Status tells how
// it goes. An accepted action sends its result once, even if the caller stops listening.
func (s *MachineService) Control(action string) (<-chan error, error) {
	if !slices.Contains([]string{"start", "stop", "restart"}, action) {
		return nil, ErrUnknownAction
	}

	if doing := s.job.begin(action); doing != "" {
		return nil, MachineBusy{Action: doing}
	}

	done := make(chan error, 1)
	go func() {
		defer close(done)
		err := s.colima.Run(action)
		if err != nil {
			err = fmt.Errorf("%s machine: %w", action, err)
		}
		s.usage.drop()
		s.job.end(err)
		done <- err
	}()

	return done, nil
}

// job is the running action on the virtual machine, and how the last one ended.
type job struct {
	mu     sync.Mutex
	doing  string
	failed bool
}

// begin returns the conflicting action, or an empty string on success.
func (j *job) begin(action string) string {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.doing != "" {
		return j.doing
	}

	j.doing, j.failed = action, false

	return ""
}

func (j *job) end(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()

	j.doing = ""
	j.failed = err != nil
}

func (j *job) state() (doing string, failed bool) {
	j.mu.Lock()
	defer j.mu.Unlock()

	return j.doing, j.failed
}
