package environment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/image"
)

func TestNewAssignsOwnedStateVolume(t *testing.T) {
	cfg, err := New("development", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if cfg.Version != Version || Version != 2 {
		t.Fatalf("version = %d, want 2", cfg.Version)
	}
	if want := StateVolumeName(cfg.ID); cfg.StateVolume != want {
		t.Fatalf("state volume = %q, want %q", cfg.StateVolume, want)
	}
	if !strings.HasPrefix(cfg.StateVolume, "opodmancode-") || !strings.HasSuffix(cfg.StateVolume, "-state") {
		t.Fatalf("state volume %q is not owned by opodmancode", cfg.StateVolume)
	}
	sandboxConfig := cfg.SandboxConfig()
	if sandboxConfig.StateVolume != cfg.StateVolume {
		t.Fatalf("sandbox state volume = %q, want %q", sandboxConfig.StateVolume, cfg.StateVolume)
	}
	if sandboxConfig.Labels["state-volume"] != cfg.StateVolume {
		t.Fatalf("state-volume label = %q, want %q", sandboxConfig.Labels["state-volume"], cfg.StateVolume)
	}
}

func TestValidateRejectsForeignStateVolumeAndVersion(t *testing.T) {
	cfg, err := New("development", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	cfg.StateVolume = "foreign-volume"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "state volume") {
		t.Fatalf("foreign state volume error = %v", err)
	}
	cfg.StateVolume = StateVolumeName(cfg.ID)
	cfg.Version = 99
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "unsupported environment config version") {
		t.Fatalf("version error = %v", err)
	}
}

func TestValidateAcceptsPackageManifestAndRejectsUnsafeNames(t *testing.T) {
	cfg, err := New("development", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	cfg.Packages = []string{"git", "g++", "libssl-dev"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid manifest: %v", err)
	}
	for _, invalid := range []string{"../etc", "git;rm", "-y", "git git"} {
		cfg.Packages = []string{invalid}
		if err := cfg.Validate(); err == nil {
			t.Fatalf("package %q should be rejected", invalid)
		}
	}
	cfg.Packages = []string{"git", "git"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate package") {
		t.Fatalf("duplicate package error = %v", err)
	}
}

func TestStoreMigratesVersion1AndPreservesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: dir}
	path, err := store.Path("development")
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	id := "0123456789abcdef0123456789abcdef"
	seed := `{
  "version": 1,
  "id": "` + id + `",
  "name": "development",
  "agent": {"type": "opencode", "version": "latest"},
  "sandbox": {"provider": "podman", "image": "debian:12-slim", "container_name": "opodmancode-development"},
  "network": {"policy": "restricted"},
  "future": true
}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatalf("write seed: %v", err)
	}

	cfg, err := store.Load("development")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Version != Version {
		t.Fatalf("migrated version = %d, want %d", cfg.Version, Version)
	}
	if want := StateVolumeName(id); cfg.StateVolume != want {
		t.Fatalf("migrated state volume = %q, want %q", cfg.StateVolume, want)
	}
	if got := strings.TrimSpace(string(cfg.UnknownFields()["future"])); got != "true" {
		t.Fatalf("unknown future = %q, want true", got)
	}
	if got := strings.TrimSpace(string(cfg.UnknownFields()["network"])); !strings.Contains(got, "restricted") {
		t.Fatalf("legacy network field = %q, want preserved but unused", got)
	}

	if err := store.Save(cfg); err != nil {
		t.Fatalf("save migrated config: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "development.json"))
	if err != nil {
		t.Fatalf("read saved: %v", err)
	}
	for _, want := range []string{`"version": 2`, `"state_volume": "` + StateVolumeName(id) + `"`, `"future": true`, `"network"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("saved config %s does not contain %s", data, want)
		}
	}
}
