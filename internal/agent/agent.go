// Package agent defines the provider-neutral agent contracts used by core.
// It must not import concrete agents.
package agent

import (
	"context"
	"encoding/json"
	"io"

	"opodmancode/internal/sandbox"
)

// Config is agent-specific configuration. Concrete agents own its fields.
type Config struct {
	Version  string
	Settings map[string]json.RawMessage
}

// LaunchOptions controls one agent invocation.
type LaunchOptions struct {
	WorkingDir string
	Args       []string
	TTY        bool
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
}

// Capabilities declares which providers and images an agent can support.
type Capabilities struct {
	Providers []string
	Images    []string
}

// SupportsProvider reports whether the agent declares support for a provider.
func (c Capabilities) SupportsProvider(name string) bool {
	return contains(c.Providers, name)
}

// SupportsImage reports whether the agent declares support for an image.
func (c Capabilities) SupportsImage(image string) bool {
	return contains(c.Images, image)
}

// AuthGuide is an optional capability for agents that support deliberate
// in-sandbox authentication. It lets the CLI print adapter-owned guidance
// without learning agent-specific commands or credential locations.
type AuthGuide interface {
	AuthInstructions() []string
}

// Agent installs, configures, and launches an agent inside a sandbox.
type Agent interface {
	Name() string
	Capabilities() Capabilities
	CheckAvailability(ctx context.Context) error
	Install(ctx context.Context, target sandbox.Sandbox) error
	Configure(ctx context.Context, target sandbox.Sandbox, config Config) error
	Launch(ctx context.Context, target sandbox.Sandbox, options LaunchOptions) error
	Version(ctx context.Context, target sandbox.Sandbox) (string, error)
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
