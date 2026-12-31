// Package app holds the rules of the Docker section: what may be removed, what a cleanup offers, and
// what belongs to a k3d cluster. It knows no HTTP.
package app

import (
	"errors"

	"local-tools/internal/docker/out/colima"
	"local-tools/internal/docker/out/engine"
)

// Application groups the services used by Docker's driving adapters.
type Application struct {
	Inventory  *InventoryService
	Containers *ContainerService
	Removal    *RemovalService
	Cleanup    *CleanupService
	Usage      *UsageService
	Machine    *MachineService
}

func NewApplication(e *engine.Client, c *colima.Client) *Application {
	usage := NewUsageService(e)
	return &Application{
		Inventory:  NewInventoryService(e),
		Containers: NewContainerService(e),
		Removal:    NewRemovalService(e, usage),
		Cleanup:    NewCleanupService(e, usage),
		Usage:      usage,
		Machine:    NewMachineService(e, c, usage),
	}
}

var (
	ErrEmptySelection  = errors.New("empty selection")
	ErrResourceMissing = errors.New("resource missing")
	ErrUnknownAction   = errors.New("unknown action")
	ErrMissingGroup    = errors.New("missing group")
)

// ConfirmRequired carries the token enforced by the application.
type ConfirmRequired struct{ Name string }

func (e ConfirmRequired) Error() string { return "volume confirmation required" }

// NotRunning reports whether err means that Docker does not answer.
func NotRunning(err error) bool { return errors.Is(err, engine.ErrUnreachable) }
