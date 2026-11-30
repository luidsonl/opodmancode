// Package runtime detects locally installed container runtimes. It does not
// start, stop, or otherwise manage containers.
package runtime

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Name identifies a supported detection target.
type Name string

const (
	Podman Name = "podman"
	Docker Name = "docker"
)

// Status is the result of probing one runtime executable.
type Status struct {
	Name      Name
	Installed bool
	Path      string
	Version   string
}

// Report is a snapshot of local runtimes.
type Report struct {
	Podman Status
	Docker Status
}

// LookPathFunc resolves an executable name to a path.
type LookPathFunc func(file string) (string, error)

// VersionFunc reads a runtime version using an argv command.
type VersionFunc func(ctx context.Context, path string) (string, error)

// Detect probes runtimes using the host PATH and argv-only version commands.
func Detect(ctx context.Context) Report {
	return DetectWith(ctx, exec.LookPath, commandVersion)
}

// DetectWith probes runtimes with injectable functions for unit testing.
// Podman is always probed before Docker for stable diagnostics.
func DetectWith(ctx context.Context, lookPath LookPathFunc, version VersionFunc) Report {
	return Report{
		Podman: probe(ctx, Podman, lookPath, version),
		Docker: probe(ctx, Docker, lookPath, version),
	}
}

// StatusFor returns the status for a runtime name.
func (r Report) StatusFor(name Name) Status {
	switch name {
	case Podman:
		return r.Podman
	case Docker:
		return r.Docker
	default:
		return Status{Name: name}
	}
}

// ErrorForActive explains why the active provider runtime cannot be used.
// The inactive runtime is diagnostic only; there is never a fallback.
func (r Report) ErrorForActive(active Name) error {
	if active != Podman && active != Docker {
		return fmt.Errorf("unsupported active provider %q", active)
	}
	if r.StatusFor(active).Installed {
		return nil
	}
	other := Podman
	if active == Podman {
		other = Docker
	}
	if r.StatusFor(other).Installed {
		return fmt.Errorf("%s is the active provider but was not found on PATH; %s is installed but is not selectable while %s is active", active, other, active)
	}
	return fmt.Errorf("%s is the active provider but was not found on PATH", active)
}

// DiagnosticForInactive returns a human-readable diagnostic for the inactive
// runtime, or empty string when it is not installed.
func (r Report) DiagnosticForInactive(active Name) string {
	other := Podman
	if active == Podman {
		other = Docker
	}
	status := r.StatusFor(other)
	if !status.Installed {
		return ""
	}
	return fmt.Sprintf("%s is installed but not selectable while %s is the active provider", other, active)
}

// ResolveAuto picks the preferred concrete provider for auto selection:
// Podman if installed, else Docker if installed, else an actionable error.
func (r Report) ResolveAuto() (Name, error) {
	if r.Podman.Installed {
		return Podman, nil
	}
	if r.Docker.Installed {
		return Docker, nil
	}
	return "", fmt.Errorf("no supported container runtime found on PATH; install podman or docker, or set `config provider podman|docker` after installing one")
}

func probe(ctx context.Context, name Name, lookPath LookPathFunc, version VersionFunc) Status {
	path, err := lookPath(string(name))
	if err != nil {
		return Status{Name: name}
	}

	status := Status{Name: name, Installed: true, Path: path}
	if raw, err := version(ctx, path); err == nil {
		status.Version = strings.TrimSpace(raw)
	}
	return status
}

func commandVersion(ctx context.Context, path string) (string, error) {
	cmd := exec.CommandContext(ctx, path, "--version")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("check %s version: %w", path, err)
	}
	return string(out), nil
}
