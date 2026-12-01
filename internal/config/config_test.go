package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadRoundTripPreservesUnknownFieldsAndPointers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	seed := `{
  "version": 2,
  "defaults": {"provider":"podman","agent":"opencode","image":"alpine:3.20","network":"host"},
  "directory_environments": {"/work/api": "curious_otter"},
  "future_section": {"enabled": true},
  "agent_hint": "opencode"
}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatalf("write seed config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Defaults.Image != "alpine:3.20" || cfg.Defaults.Network != "host" {
		t.Fatalf("defaults = %+v, want alpine/host", cfg.Defaults)
	}
	selected, err := cfg.DirectoryEnvironment("/work/api")
	if err != nil || selected != "curious_otter" {
		t.Fatalf("directory pointer = %q, err = %v", selected, err)
	}
	if err := cfg.SetDirectoryEnvironment("/work/api", "brave_panda"); err != nil {
		t.Fatalf("set directory pointer: %v", err)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved config: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse saved config: %v", err)
	}
	if got := string(raw["directory_environments"]); !strings.Contains(got, "brave_panda") {
		t.Fatalf("directory_environments = %s, want brave_panda", got)
	}
	for _, key := range []string{"future_section", "agent_hint"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("unknown field %q was not preserved", key)
		}
	}
	if got := strings.TrimSpace(string(cfg.UnknownFields()["agent_hint"])); got != `"opencode"` {
		t.Fatalf("UnknownFields agent_hint = %s, want opencode", got)
	}
}

func TestLoadMigratesLegacyConfigWithoutActiveFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	seed := `{"version":1,"default_environment":"old","future":{"a":1}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatalf("write seed config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	if cfg.Version != Version {
		t.Fatalf("version = %d, want %d", cfg.Version, Version)
	}
	if len(cfg.DirectoryEnvironments) != 0 {
		t.Fatalf("legacy active env must not become a directory pointer: %+v", cfg.DirectoryEnvironments)
	}
	if cfg.Defaults.Provider != "podman" || cfg.Defaults.Image == "" {
		t.Fatalf("defaults were not initialized: %+v", cfg.Defaults)
	}
	if _, ok := cfg.UnknownFields()["default_environment"]; !ok {
		t.Fatal("legacy default_environment field was not preserved")
	}
}

func TestLoadMissingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if _, err := Load(path); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("load missing config error = %v, want ErrNotInitialized", err)
	}
}

func TestLoadRejectsUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"version": 3}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := Load(path); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("load future config error = %v, want ErrUnsupportedVersion", err)
	}
}

func TestDirectoryPointerRules(t *testing.T) {
	cfg := New()
	if _, err := cfg.DirectoryEnvironment("/work/api"); !errors.Is(err, ErrNoDirectoryEnvironment) {
		t.Fatalf("missing pointer error = %v, want ErrNoDirectoryEnvironment", err)
	}

	if err := cfg.SetDirectoryEnvironment("/work/api", "curious_otter"); err != nil {
		t.Fatalf("set pointer: %v", err)
	}
	for _, dir := range []string{"/work/api", "/work/api/sub"} {
		if err := cfg.SetDirectoryEnvironment(dir, "brave_panda"); err != nil {
			t.Fatalf("set pointer %s: %v", dir, err)
		}
	}
	if got := cfg.ClearEnvironmentReferences("brave_panda"); got != 2 {
		t.Fatalf("cleared %d pointers, want 2", got)
	}
	if _, err := cfg.DirectoryEnvironment("/work/api"); !errors.Is(err, ErrNoDirectoryEnvironment) {
		t.Fatalf("pointer was not cleared: %v", err)
	}
}

func TestDefaultValidation(t *testing.T) {
	cfg := New()
	if err := cfg.SetDefaults(Defaults{Provider: "docker", Agent: "opencode", Image: "alpine:3.20", Network: "default"}); err != nil {
		t.Fatalf("docker preference should be storable: %v", err)
	}
	if err := cfg.SetDefaults(Defaults{Provider: "podman", Agent: "opencode", Image: "ubuntu:latest", Network: "default"}); err == nil {
		t.Fatal("unsupported image default was accepted")
	}
	if err := cfg.SetDefaults(Defaults{Provider: "podman", Agent: "opencode", Image: "debian:12-slim", Network: "bridge"}); err == nil {
		t.Fatal("unsupported network default was accepted")
	}
}

func TestEnvironmentNameValidation(t *testing.T) {
	for _, name := range []string{"curious_otter", "brave-panda", "env2", "dev-1"} {
		if err := ValidateEnvironmentName(name); err != nil {
			t.Fatalf("validate %q: %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "../dev", "a/b", "Upper", "_lead", "tail_", "dev name"} {
		if err := ValidateEnvironmentName(name); err == nil {
			t.Fatalf("validate %q: expected error", name)
		}
	}
}

func TestSaveUsesPrivatePermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".config", "opodmancode")
	path := filepath.Join(dir, "config.json")
	if err := Save(path, New()); err != nil {
		t.Fatalf("save config: %v", err)
	}

	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Fatalf("config permissions = %o, want 600", got)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat config dir: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Fatalf("config dir permissions = %o, want 700", got)
	}
}

func TestDefaultsAcceptDockerAsActiveProvider(t *testing.T) {
	cfg := New()
	cfg.Defaults.Provider = "docker"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate docker active provider: %v", err)
	}
	cfg.Defaults.Provider = "containerd"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "unsupported default provider") {
		t.Fatalf("unsupported provider error = %v", err)
	}
}

func TestClipboardSetting(t *testing.T) {
	cfg := New()
	if cfg.Clipboard != ClipboardOn || !cfg.ClipboardEnabled() {
		t.Fatalf("default clipboard = %q, want on", cfg.Clipboard)
	}
	if err := cfg.SetClipboard(ClipboardOff); err != nil {
		t.Fatalf("set clipboard off: %v", err)
	}
	if cfg.ClipboardEnabled() {
		t.Fatal("clipboard still enabled after setting off")
	}
	if err := cfg.SetClipboard("maybe"); err == nil || !strings.Contains(err.Error(), "clipboard") {
		t.Fatalf("invalid clipboard error = %v, want a clipboard validation error", err)
	}
	if cfg.Clipboard != ClipboardOff {
		t.Fatalf("invalid value changed clipboard to %q", cfg.Clipboard)
	}
	if err := cfg.SetClipboard(""); err != nil || cfg.Clipboard != ClipboardOn {
		t.Fatalf("empty set = %v, clipboard = %q; want on", err, cfg.Clipboard)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate with clipboard on: %v", err)
	}
	cfg.Clipboard = "invalid"
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid clipboard setting passed validation")
	}
}

func TestClipboardDefaultsOnForOlderConfigs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	seed := `{"version":2,"defaults":{"provider":"podman","agent":"opencode","image":"debian:12-slim","network":"default"}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatalf("write seed config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Clipboard != ClipboardOn || !cfg.ClipboardEnabled() {
		t.Fatalf("missing clipboard field = %q, want on", cfg.Clipboard)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved config: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse saved config: %v", err)
	}
	if got := strings.TrimSpace(string(raw["clipboard"])); got != `"on"` {
		t.Fatalf("persisted clipboard = %s, want \"on\"", got)
	}
}

func TestLoadRejectsInvalidClipboardSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	seed := `{"version":2,"clipboard":"sometimes","defaults":{"provider":"podman","agent":"opencode","image":"debian:12-slim","network":"default"}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatalf("write seed config: %v", err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "clipboard") {
		t.Fatalf("load invalid clipboard error = %v, want clipboard validation error", err)
	}
}

func TestGitConfigValidationAndPersistence(t *testing.T) {
	cfg := New()
	if !cfg.Git.IsZero() {
		t.Fatal("new config should have zero git config")
	}
	if err := cfg.SetGit(GitConfig{UserName: "Luidson Lima", UserEmail: "luidson@example.com"}); err != nil {
		t.Fatalf("SetGit: %v", err)
	}
	if cfg.Git.UserName != "Luidson Lima" || cfg.Git.UserEmail != "luidson@example.com" {
		t.Fatalf("git = %+v", cfg.Git)
	}
	if err := cfg.SetGit(GitConfig{UserName: "bad\nname"}); err == nil {
		t.Fatal("expected invalid git user.name")
	}
	if cfg.Git.UserName != "Luidson Lima" {
		t.Fatalf("invalid SetGit mutated config: %+v", cfg.Git)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Git != cfg.Git {
		t.Fatalf("loaded git = %+v, want %+v", loaded.Git, cfg.Git)
	}
}
