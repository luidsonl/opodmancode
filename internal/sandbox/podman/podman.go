// Package podman registers the Podman adapter identifier and runtime checks.
// Container lifecycle behavior is implemented in the Podman integration phase.
package podman

import (
	"context"
	"errors"

	"opodmancode/internal/image"
	"opodmancode/internal/runtime"
	"opodmancode/internal/sandbox"
)

// ErrNotReady marks adapter behavior that belongs to a later implementation phase.
var ErrNotReady = errors.New("podman adapter behavior not implemented yet")

// Adapter declares Podman compatibility and checks local runtime availability.
type Adapter struct{}

// New returns a Podman adapter instance.
func New() Adapter { return Adapter{} }

func (Adapter) Name() string { return "podman" }

func (Adapter) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{
		Agents: []string{"opencode"},
		Images: image.Supported(),
	}
}

func (Adapter) CheckAvailability(ctx context.Context) error {
	return runtime.Detect(ctx).Error()
}

func (Adapter) Create(context.Context, sandbox.Config) (sandbox.Sandbox, error) {
	return nil, ErrNotReady
}

func (Adapter) Attach(context.Context, string) (sandbox.Sandbox, error) {
	return nil, ErrNotReady
}

func (Adapter) Remove(context.Context, string) error { return ErrNotReady }

var _ sandbox.SandboxProvider = Adapter{}
