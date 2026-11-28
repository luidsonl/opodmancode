// Package runtime detects locally installed container runtimes. It does not
// start, stop, or otherwise manage containers.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Name identifies a supported detection target.
type Name string

const (
	// Podman is the only provider used by v1.
	Podman Name = "podman"
	// Docker is detected for diagnostics only; it is never used as a fallback.
	Docker Name = "docker"
)

// Status is the result of probing one runtime executable.
type Status struct {
	Name      Name
	Installed bool
	Path      string
	Version   string
}

// Report is a Podman-first snapshot of local runtimes.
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
// Podman is always probed before Docker.
func DetectWith(ctx context.Context, lookPath LookPathFunc, version VersionFunc) Report {
	return Report{
		Podman: probe(ctx, Podman, lookPath, version),
		Docker: probe(ctx, Docker, lookPath, version),
	}
}

// Preferred returns the runtime v1 selects when available.
func (Report) Preferred() Name {
	return Podman
}

// Selected returns the preferred runtime when it is installed.
func (r Report) Selected() (Status, bool) {
	if r.Podman.Installed {
		return r.Podman, true
	}
	return Status{}, false
}

// Error explains why no usable provider is available, if that is the case.
func (r Report) Error() error {
	if r.Podman.Installed {
		return nil
	}
	if r.Docker.Installed {
		return errors.New("podman is required; docker is installed but unsupported by opodmancode")
	}
	return errors.New("podman is required but was not found on PATH")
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
