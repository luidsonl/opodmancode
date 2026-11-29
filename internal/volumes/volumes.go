// Package volumes canonicalizes host directories and derives the single
// /workspace bind used by a directory-scoped environment. It never starts a
// container and never writes to the host directory.
package volumes

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"opodmancode/internal/sandbox"
)

const (
	// WorkspaceRoot is the only supported destination for an environment mount.
	WorkspaceRoot = "/workspace"
	// ModeReadWrite is the only supported bind mode in v1.
	ModeReadWrite = "rw"
)

var (
	// ErrTraversal means a path contains an explicit parent component.
	ErrTraversal = errors.New("path contains parent traversal")
	// ErrSensitive means a path is a protected host location.
	ErrSensitive = errors.New("sensitive host path")
	// ErrOutsideRoot means a target directory is not covered by an env root.
	ErrOutsideRoot = errors.New("directory is outside the environment root")
	// ErrInvalidMount means a persisted mount does not match the directory model.
	ErrInvalidMount = errors.New("invalid environment mount")
)

// Resolve turns an absolute, relative, or `.` path into a canonical directory.
func Resolve(input string) (string, error) {
	if input == "" {
		return "", errors.New("path is required")
	}
	if hasParentTraversal(input) {
		return "", fmt.Errorf("%w: %q", ErrTraversal, input)
	}
	if !filepath.IsAbs(input) {
		abs, err := filepath.Abs(input)
		if err != nil {
			return "", fmt.Errorf("resolve relative path %q: %w", input, err)
		}
		input = abs
	}
	return Canonicalize(input)
}

// Canonicalize resolves symlinks, requires an existing directory, and rejects
// explicit parent traversal and sensitive host locations.
func Canonicalize(input string) (string, error) {
	if !filepath.IsAbs(input) {
		return "", fmt.Errorf("path must be absolute: %q", input)
	}
	if hasParentTraversal(input) {
		return "", fmt.Errorf("%w: %q", ErrTraversal, input)
	}
	resolved, err := filepath.EvalSymlinks(input)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", input, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("inspect path %q: %w", input, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("path %q is not a directory", input)
	}
	resolved = filepath.Clean(resolved)
	if err := checkSensitive(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func hasParentTraversal(input string) bool {
	for _, part := range strings.Split(filepath.ToSlash(input), "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

// ValidateStoredDirectory checks a persisted canonical directory without
// requiring the path to exist on the current machine.
func ValidateStoredDirectory(dir string) error {
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if part == ".." {
			return fmt.Errorf("%w: %q", ErrTraversal, dir)
		}
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return fmt.Errorf("directory must be a clean absolute path: %q", dir)
	}
	return checkSensitive(dir)
}

// NewMount derives the one read/write bind for an environment directory.
func NewMount(root string) sandbox.Mount {
	return sandbox.Mount{Host: root, Target: WorkspaceRoot, Mode: ModeReadWrite}
}

// ValidateMount checks that a persisted mount matches the directory model.
func ValidateMount(mount sandbox.Mount) error {
	if mount.Target != WorkspaceRoot || path.Clean(mount.Target) != WorkspaceRoot {
		return fmt.Errorf("%w: target must be %s, got %q", ErrInvalidMount, WorkspaceRoot, mount.Target)
	}
	if mount.Mode != ModeReadWrite {
		return fmt.Errorf("%w: unsupported mode %q", ErrInvalidMount, mount.Mode)
	}
	return ValidateStoredDirectory(mount.Host)
}

// Covers reports whether target is the environment root or a descendant.
func Covers(root, target string) bool {
	_, err := WorkDir(root, target)
	return err == nil
}

// WorkDir maps a covered target directory to /workspace or a subdirectory.
func WorkDir(root, target string) (string, error) {
	if err := ValidateStoredDirectory(root); err != nil {
		return "", err
	}
	if !filepath.IsAbs(target) || filepath.Clean(target) != target {
		return "", fmt.Errorf("target must be a clean absolute path: %q", target)
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", fmt.Errorf("%w: %q is not under %q", ErrOutsideRoot, target, root)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: %q is not under %q", ErrOutsideRoot, target, root)
	}
	if rel == "." {
		return WorkspaceRoot, nil
	}
	workdir := path.Join(WorkspaceRoot, filepath.ToSlash(rel))
	if workdir == WorkspaceRoot || !strings.HasPrefix(workdir, WorkspaceRoot+"/") {
		return "", fmt.Errorf("%w: %q maps outside %s", ErrOutsideRoot, target, WorkspaceRoot)
	}
	return workdir, nil
}

func checkSensitive(host string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = filepath.Clean(resolved)
	}
	if host == home {
		return fmt.Errorf("%w: %s", ErrSensitive, host)
	}

	rel, err := filepath.Rel(home, host)
	if err == nil && !strings.HasPrefix(rel, "..") {
		for _, forbidden := range []string{
			".ssh", ".aws", ".kube", ".gnupg", ".password-store", ".mozilla",
			".config/gcloud", ".config/gh", ".config/chromium", ".config/google-chrome",
			"Library/Application Support/Google/Chrome", "Library/Application Support/Firefox",
		} {
			suffix := filepath.FromSlash(forbidden)
			if rel == suffix || strings.HasPrefix(rel, suffix+string(os.PathSeparator)) {
				return fmt.Errorf("%w: %s", ErrSensitive, host)
			}
		}
	}
	return nil
}
