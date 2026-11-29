// Package volumes canonicalizes host paths and enforces per-environment bind
// mount authorization. It is provider-neutral and never starts a container.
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
	// WorkspaceRoot is the only supported destination root for bind mounts.
	WorkspaceRoot = "/workspace"
	// StateRoot is reserved for the environment's state volume.
	StateRoot = "/state"
	// ModeReadWrite and ModeReadOnly are the supported bind modes.
	ModeReadWrite = "rw"
	ModeReadOnly  = "ro"
)

var (
	// ErrUnauthorized means the directory has not been authorized for the env.
	ErrUnauthorized = errors.New("directory is not authorized for this environment")
	// ErrSymlink means a path component is a symbolic link.
	ErrSymlink = errors.New("path contains a symbolic link")
	// ErrTraversal means a path contains an explicit parent component.
	ErrTraversal = errors.New("path contains parent traversal")
	// ErrSensitive means a path is a protected host location.
	ErrSensitive = errors.New("sensitive host path")
	// ErrOverlap means two host paths or two targets intersect.
	ErrOverlap = errors.New("mount overlaps another mount")
	// ErrConflict means a destination is already used or reserved.
	ErrConflict = errors.New("mount destination conflicts with another mount or reserved path")
)

// Canonicalize accepts an absolute directory path with no explicit traversal
// or symlink components, requires every component to exist, and returns the
// cleaned absolute path.
func Canonicalize(input string) (string, error) {
	if input == "" {
		return "", errors.New("path is required")
	}
	if !filepath.IsAbs(input) {
		return "", fmt.Errorf("path must be absolute: %q", input)
	}
	for _, part := range strings.Split(filepath.ToSlash(input), "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: %q", ErrTraversal, input)
		}
	}

	current := string(os.PathSeparator)
	for _, part := range strings.Split(filepath.ToSlash(input), "/") {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return "", fmt.Errorf("resolve path %q: %w", input, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: %q", ErrSymlink, input)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("path %q is not a directory", input)
		}
	}
	return filepath.Clean(current), nil
}

// ValidateStored checks persisted mounts without requiring host paths to
// exist on the current machine.
func ValidateStored(mounts []sandbox.Mount) error {
	for i, mount := range mounts {
		if !filepath.IsAbs(mount.Host) || hasTraversal(mount.Host) {
			return fmt.Errorf("mount %d host must be an absolute path without traversal: %q", i, mount.Host)
		}
		if err := validateTarget(mount.Target); err != nil {
			return fmt.Errorf("mount %d: %w", i, err)
		}
		switch mount.Mode {
		case ModeReadWrite, ModeReadOnly:
		default:
			return fmt.Errorf("mount %d has unsupported mode %q", i, mount.Mode)
		}
		if err := checkSensitive(filepath.Clean(mount.Host)); err != nil {
			return fmt.Errorf("mount %d: %w", i, err)
		}
		for j := 0; j < i; j++ {
			if pathsOverlap(mounts[j].Host, mount.Host) {
				return fmt.Errorf("%w: %q and %q", ErrOverlap, mounts[j].Host, mount.Host)
			}
			if pathsOverlap(mounts[j].Target, mount.Target) {
				return fmt.Errorf("%w: %q and %q", ErrConflict, mounts[j].Target, mount.Target)
			}
		}
	}
	return nil
}

// Authorize canonicalizes rawPath and returns a mount for it. It rejects
// sensitive locations, overlapping host paths, and conflicting destinations.
func Authorize(existing []sandbox.Mount, rawPath, mode string) (sandbox.Mount, error) {
	host, err := Canonicalize(rawPath)
	if err != nil {
		return sandbox.Mount{}, err
	}
	if err := checkSensitive(host); err != nil {
		return sandbox.Mount{}, err
	}
	if mode == "" {
		mode = ModeReadWrite
	}
	if mode != ModeReadWrite && mode != ModeReadOnly {
		return sandbox.Mount{}, fmt.Errorf("unsupported mount mode %q", mode)
	}

	target := path.Join(WorkspaceRoot, filepath.Base(host))
	if err := validateTarget(target); err != nil {
		return sandbox.Mount{}, err
	}
	next := sandbox.Mount{Host: host, Target: target, Mode: mode}
	for _, mount := range existing {
		if pathsOverlap(mount.Host, next.Host) {
			return sandbox.Mount{}, fmt.Errorf("%w: %q overlaps %q", ErrOverlap, next.Host, mount.Host)
		}
		if pathsOverlap(mount.Target, next.Target) {
			return sandbox.Mount{}, fmt.Errorf("%w: %q conflicts with %q", ErrConflict, next.Target, mount.Target)
		}
	}
	return next, nil
}

// Resolve returns the mount authorized for rawPath. Missing authorizations
// are reported as ErrUnauthorized so callers can suggest `volumes add`.
func Resolve(existing []sandbox.Mount, rawPath string) (sandbox.Mount, error) {
	host, err := Canonicalize(rawPath)
	if err != nil {
		return sandbox.Mount{}, err
	}
	for _, mount := range existing {
		if filepath.Clean(mount.Host) == host {
			return mount, nil
		}
	}
	return sandbox.Mount{}, fmt.Errorf("%w: %s", ErrUnauthorized, host)
}

func validateTarget(target string) error {
	if !path.IsAbs(target) || hasTraversal(target) || path.Clean(target) != target {
		return fmt.Errorf("mount target must be a clean absolute path: %q", target)
	}
	if target == WorkspaceRoot {
		return fmt.Errorf("%w: %q is reserved", ErrConflict, target)
	}
	rel, err := filepath.Rel(filepath.FromSlash(WorkspaceRoot), filepath.FromSlash(target))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("mount target %q must be inside %s", target, WorkspaceRoot)
	}
	if target == StateRoot || strings.HasPrefix(target, StateRoot+"/") {
		return fmt.Errorf("%w: %q is reserved for the state volume", ErrConflict, target)
	}
	return nil
}

func checkSensitive(host string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	home = filepath.Clean(home)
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

func hasTraversal(value string) bool {
	for _, part := range strings.Split(filepath.ToSlash(value), "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func pathsOverlap(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b) || isUnder(a, b) || isUnder(b, a)
}

func isUnder(candidate, root string) bool {
	candidate = filepath.Clean(candidate)
	root = filepath.Clean(root)
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
