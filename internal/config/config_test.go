package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadRoundTripPreservesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	seed := `{
  "version": 1,
  "default_environment": "development",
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
	active, err := cfg.ActiveEnvironment()
	if err != nil {
		t.Fatalf("active environment: %v", err)
	}
	if active != "development" {
		t.Fatalf("active = %q, want development", active)
	}

	if err := cfg.SetActiveEnvironment("production"); err != nil {
		t.Fatalf("set active environment: %v", err)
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
	if got := string(raw["default_environment"]); got != `"production"` {
		t.Fatalf("default_environment = %s, want production", got)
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

func TestLoadMissingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if _, err := Load(path); !errors.Is(err, ErrNotInitialized) {
		t.Fatalf("load missing config error = %v, want ErrNotInitialized", err)
	}
}

func TestLoadRejectsUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"version": 2}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := Load(path); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("load future config error = %v, want ErrUnsupportedVersion", err)
	}
}

func TestActiveEnvironmentRules(t *testing.T) {
	cfg := New()
	if _, err := cfg.ActiveEnvironment(); !errors.Is(err, ErrNoActiveEnvironment) {
		t.Fatalf("missing active error = %v, want ErrNoActiveEnvironment", err)
	}

	if err := cfg.SetActiveEnvironment("development"); err != nil {
		t.Fatalf("set active environment: %v", err)
	}
	active, err := cfg.ActiveEnvironment()
	if err != nil || active != "development" {
		t.Fatalf("active = %q, err = %v", active, err)
	}

	cfg.ClearActiveEnvironment()
	if _, err := cfg.ActiveEnvironment(); !errors.Is(err, ErrNoActiveEnvironment) {
		t.Fatalf("cleared active error = %v, want ErrNoActiveEnvironment", err)
	}
}

func TestEnvironmentNameValidation(t *testing.T) {
	valid := []string{"development", "dev-1", "env.name"}
	for _, name := range valid {
		if err := validateName("environment", name); err != nil {
			t.Fatalf("validate %q: %v", name, err)
		}
	}

	invalid := []string{"", ".", "..", "../dev", "a/b", `a\b`, "dev\n"}
	for _, name := range invalid {
		if err := validateName("environment", name); err == nil {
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
