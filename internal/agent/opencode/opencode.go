// Package opencode registers the OpenCode adapter identifier. Installation
// and launch behavior are implemented in the OpenCode integration phase.
package opencode

import (
	"context"
	"errors"

	"opodmancode/internal/agent"
	"opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

// ErrNotReady marks adapter behavior that belongs to a later implementation phase.
var ErrNotReady = errors.New("opencode adapter behavior not implemented yet")

// Adapter declares OpenCode compatibility.
type Adapter struct{}

// New returns an OpenCode adapter instance.
func New() Adapter { return Adapter{} }

func (Adapter) Name() string { return "opencode" }

func (Adapter) Capabilities() agent.Capabilities {
	return agent.Capabilities{
		Providers: []string{"podman"},
		Images:    image.Supported(),
	}
}

func (Adapter) CheckAvailability(context.Context) error { return ErrNotReady }

func (Adapter) Install(context.Context, sandbox.Sandbox) error { return ErrNotReady }

func (Adapter) Configure(context.Context, sandbox.Sandbox, agent.Config) error {
	return ErrNotReady
}

func (Adapter) Launch(context.Context, sandbox.Sandbox, agent.LaunchOptions) error {
	return ErrNotReady
}

func (Adapter) Version(context.Context, sandbox.Sandbox) (string, error) {
	return "", ErrNotReady
}

var _ agent.Agent = Adapter{}
