// Package sandbox defines the provider-neutral sandbox contracts used by core.
// It must not import concrete providers.
package sandbox

import (
	"context"
	"errors"
	"io"
)

var (
	// ErrNotFound means a managed sandbox does not exist. Providers must wrap it
	// only when positively determined from ownership-aware inspection.
	ErrNotFound = errors.New("managed sandbox not found")
	// ErrOwnershipMismatch means a container is managed by the application but
	// belongs to a different environment. It must never be treated as absent.
	ErrOwnershipMismatch = errors.New("managed sandbox ownership mismatch")
)

// Status is the lifecycle state of a sandbox.
type Status string

const (
	StatusUnknown Status = "unknown"
	StatusAbsent  Status = "absent"
	StatusStopped Status = "stopped"
	StatusRunning Status = "running"
)

// Mount is a bind mount requested for a sandbox. Authorization is enforced
// before a Mount reaches this layer.
type Mount struct {
	Host   string
	Target string
	Mode   string
}

// Config is provider-neutral sandbox creation input. Network is fixed at
// creation; v1 accepts only "default" or "host" (ADR-0005/0007).
type Config struct {
	Name    string
	Image   string
	Labels  map[string]string
	Mounts  []Mount
	Network string
}

// ExecOptions controls one command execution.
type ExecOptions struct {
	WorkingDir string
	Env        []string
	TTY        bool
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
}

// ShellOptions controls an interactive shell.
type ShellOptions struct {
	WorkingDir string
	Env        []string
	TTY        bool
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
}

// Info is the observed state of a sandbox.
type Info struct {
	ID     string
	Name   string
	Status Status
	Labels map[string]string
}

// Sandbox is a handle to one existing sandbox. Agent adapters receive this
// handle and do not need to know which provider implements it.
type Sandbox interface {
	ID() string
	Inspect(ctx context.Context) (Info, error)
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Restart(ctx context.Context) error
	Exec(ctx context.Context, command []string, options ExecOptions) error
	Shell(ctx context.Context, options ShellOptions) error
}

// Capabilities declares which agents and images a provider can support.
type Capabilities struct {
	Agents []string
	Images []string
}

// SupportsAgent reports whether the provider declares support for an agent.
func (c Capabilities) SupportsAgent(name string) bool {
	return contains(c.Agents, name)
}

// SupportsImage reports whether the provider declares support for an image.
func (c Capabilities) SupportsImage(image string) bool {
	return contains(c.Images, image)
}

// SandboxProvider manages sandbox lifecycle without exposing provider details.
type SandboxProvider interface {
	Name() string
	Capabilities() Capabilities
	CheckAvailability(ctx context.Context) error
	Create(ctx context.Context, config Config) (Sandbox, error)
	// Attach and Remove require the expected ownership labels from the
	// canonical environment config; a mismatched container is never operated.
	Attach(ctx context.Context, id string, expectedLabels map[string]string) (Sandbox, error)
	Remove(ctx context.Context, id string, expectedLabels map[string]string) error
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
