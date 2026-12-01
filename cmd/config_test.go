package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/config"
)

func TestConfigClipboardCommand(t *testing.T) {
	deps := newCmdTestDeps(t)

	out := mustExecute(t, deps, "", "config")
	if !strings.Contains(out, "clipboard: on") {
		t.Fatalf("config output %q does not contain the default clipboard setting", out)
	}

	out = mustExecute(t, deps, "", "config", "clipboard", "off")
	if !strings.Contains(out, "clipboard: off") {
		t.Fatalf("config output %q does not show clipboard off", out)
	}
	if got := storedGlobalConfig(t, deps).Clipboard; got != config.ClipboardOff {
		t.Fatalf("stored clipboard = %q, want off", got)
	}

	out, err := executeRootCommand(deps, "", "config", "clipboard", "maybe")
	if err == nil || !strings.Contains(err.Error(), "unsupported clipboard setting") {
		t.Fatalf("invalid clipboard output = %q, err = %v; want a validation error", out, err)
	}
	if got := storedGlobalConfig(t, deps).Clipboard; got != config.ClipboardOff {
		t.Fatalf("invalid value changed stored clipboard to %q", got)
	}

	mustExecute(t, deps, "", "config", "clipboard", "on")
	if got := storedGlobalConfig(t, deps).Clipboard; got != config.ClipboardOn {
		t.Fatalf("stored clipboard = %q, want on after re-enabling", got)
	}
}

func TestEnvFactoriesClipboardSettingGatesFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := config.New()
	if err := config.Save(path, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	factories := newEnvFactories()
	factories.configPath = func() (string, error) { return path, nil }

	manager, err := buildManager(factories)
	if err != nil {
		t.Fatalf("build manager with clipboard on: %v", err)
	}
	if manager.Clipboard == nil {
		t.Fatal("clipboard filter was not injected while the setting is on")
	}

	cfg.Clipboard = config.ClipboardOff
	if err := config.Save(path, cfg); err != nil {
		t.Fatalf("save config with clipboard off: %v", err)
	}
	manager, err = buildManager(factories)
	if err != nil {
		t.Fatalf("build manager with clipboard off: %v", err)
	}
	if manager.Clipboard != nil {
		t.Fatal("clipboard filter was injected while the setting is off")
	}
}
