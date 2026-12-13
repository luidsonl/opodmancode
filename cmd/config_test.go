package cmd

import (
	"io"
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

func TestConfigEditRequiresInteractiveTerminal(t *testing.T) {
	deps := newCmdTestDeps(t)
	_, err := executeRootCommand(deps, "", "config", "edit")
	if err == nil || !strings.Contains(err.Error(), "interactive terminal") {
		t.Fatalf("config edit error = %v, want interactive terminal error", err)
	}
}

func TestConfigEditUpdatesValues(t *testing.T) {
	deps := newCmdTestDeps(t)
	orig := configIsTerminal
	configIsTerminal = func(io.Reader) bool { return true }
	t.Cleanup(func() { configIsTerminal = orig })

	// Select network (6), set to host, then quit.
	out := mustExecute(t, deps, "6\nhost\nq\n", "config", "edit")
	if !strings.Contains(out, "Environment defaults") {
		t.Fatalf("config edit output missing environment defaults: %q", out)
	}
	if got := storedGlobalConfig(t, deps).Defaults.Network; got != "host" {
		t.Fatalf("stored network = %q, want host", got)
	}
}

func TestConfigGitCommands(t *testing.T) {
	deps := newCmdTestDeps(t)
	out := mustExecute(t, deps, "", "config", "git.user.name", "Luidson Lima")
	if !strings.Contains(out, "user.name: Luidson Lima") {
		t.Fatalf("config output missing git user.name: %q", out)
	}
	out = mustExecute(t, deps, "", "config", "git.user.email", "luidson@example.com")
	if !strings.Contains(out, "user.email: luidson@example.com") {
		t.Fatalf("config output missing git user.email: %q", out)
	}
	cfg := storedGlobalConfig(t, deps)
	if cfg.Git.UserName != "Luidson Lima" || cfg.Git.UserEmail != "luidson@example.com" {
		t.Fatalf("git config = %+v", cfg.Git)
	}
}

func TestConfigStopOnExitCommand(t *testing.T) {
	deps := newCmdTestDeps(t)
	out := mustExecute(t, deps, "", "config")
	if !strings.Contains(out, "stop-on-exit: off") {
		t.Fatalf("config output missing default stop-on-exit: %q", out)
	}

	out = mustExecute(t, deps, "", "config", "stop-on-exit", "on")
	if !strings.Contains(out, "stop-on-exit: on") {
		t.Fatalf("config output missing stop-on-exit on: %q", out)
	}
	if got := storedGlobalConfig(t, deps).StopOnExit; got != "on" {
		t.Fatalf("stored stop_on_exit = %q, want on", got)
	}

	_, err := executeRootCommand(deps, "", "config", "stop-on-exit", "maybe")
	if err == nil || !strings.Contains(err.Error(), "unsupported stop-on-exit setting") {
		t.Fatalf("invalid stop-on-exit error = %v", err)
	}
	if got := storedGlobalConfig(t, deps).StopOnExit; got != "on" {
		t.Fatalf("invalid value changed stop_on_exit = %q", got)
	}
}

