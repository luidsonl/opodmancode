package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"opodmancode/internal/config"
	"opodmancode/internal/sandbox"
)

func TestEnvUsePersistsSelectionWithoutSandboxChanges(t *testing.T) {
	factories, provider := envTestFactories(t)

	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create development: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "create", "production"); err != nil {
		t.Fatalf("create production: %v", err)
	}

	before := make(map[string]sandbox.Status, len(provider.sandboxes))
	for name, target := range provider.sandboxes {
		before[name] = target.status
	}

	out, err := executeEnv(t, factories, "env", "use", "development")
	if err != nil {
		t.Fatalf("use: %v\n%s", err, out)
	}
	if !strings.Contains(out, "active environment: development") {
		t.Fatalf("use output = %q", out)
	}

	if len(provider.sandboxes) != len(before) {
		t.Fatalf("sandbox count changed: %d -> %d", len(before), len(provider.sandboxes))
	}
	for name, status := range before {
		if provider.sandboxes[name].status != status {
			t.Fatalf("sandbox %s status changed from %s to %s", name, status, provider.sandboxes[name].status)
		}
	}

	out, err = executeEnv(t, factories, "env", "current")
	if err != nil {
		t.Fatalf("current: %v\n%s", err, out)
	}
	if !strings.Contains(out, "development") {
		t.Fatalf("current output = %q", out)
	}

	cfg, err := loadGlobalConfig(factories)
	if err != nil {
		t.Fatalf("load global config: %v", err)
	}
	active, err := cfg.ActiveEnvironment()
	if err != nil || active != "development" {
		t.Fatalf("active = %q, err = %v", active, err)
	}
}

func TestEnvLsMarksActiveEnvironment(t *testing.T) {
	factories, _ := envTestFactories(t)

	for _, name := range []string{"alpha", "beta"} {
		if _, err := executeEnv(t, factories, "env", "create", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if _, err := executeEnv(t, factories, "env", "use", "beta"); err != nil {
		t.Fatalf("use: %v", err)
	}

	out, err := executeEnv(t, factories, "env", "ls")
	if err != nil {
		t.Fatalf("ls: %v\n%s", err, out)
	}
	if !strings.Contains(out, "beta (active)") {
		t.Fatalf("missing active marker: %s", out)
	}
	if strings.Contains(out, "alpha (active)") {
		t.Fatalf("wrong active marker: %s", out)
	}
}

func TestEnvOverrideIsOneCommandOnly(t *testing.T) {
	factories, _ := envTestFactories(t)

	for _, name := range []string{"development", "production"} {
		if _, err := executeEnv(t, factories, "env", "create", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	out, err := executeEnv(t, factories, "env", "inspect", "--env", "production")
	if err != nil {
		t.Fatalf("inspect with override: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"name": "production"`) {
		t.Fatalf("override output = %s", out)
	}

	cfg, err := loadGlobalConfig(factories)
	if err != nil {
		t.Fatalf("load global config: %v", err)
	}
	active, err := cfg.ActiveEnvironment()
	if err != nil || active != "development" {
		t.Fatalf("override mutated active selection: %q, %v", active, err)
	}
}

func TestEnvCommandsFailWhenActiveEnvironmentIsStale(t *testing.T) {
	factories, _ := envTestFactories(t)

	if _, err := executeEnv(t, factories, "env", "create", "temporary"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "temporary"); err != nil {
		t.Fatalf("use: %v", err)
	}
	manager, err := factories.manager()
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	if err := manager.Remove(context.Background(), "temporary"); err != nil {
		t.Fatalf("remove: %v", err)
	}

	out, err := executeEnv(t, factories, "env", "current")
	if err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("current error = %v, want stale-environment error\n%s", err, out)
	}

	out, err = executeEnv(t, factories, "env", "start")
	if err == nil || !strings.Contains(err.Error(), "environment") {
		t.Fatalf("start error = %v, want environment error\n%s", err, out)
	}
}

func TestRemovingActiveEnvironmentRequiresReplacementOrClear(t *testing.T) {
	factories, provider := envTestFactories(t)

	for _, name := range []string{"development", "production"} {
		if _, err := executeEnv(t, factories, "env", "create", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	out, err := executeEnv(t, factories, "env", "rm", "development", "--force")
	if err == nil || !strings.Contains(err.Error(), "--clear-active") {
		t.Fatalf("rm active error = %v, want replacement guidance\n%s", err, out)
	}
	if len(provider.sandboxes) != 2 {
		t.Fatal("active sandbox was removed without replacement or clear")
	}

	out, err = executeEnv(t, factories, "env", "rm", "development", "--force", "--use", "production")
	if err != nil {
		t.Fatalf("rm with replacement: %v\n%s", err, out)
	}
	cfg, err := loadGlobalConfig(factories)
	if err != nil {
		t.Fatalf("load global config: %v", err)
	}
	active, err := cfg.ActiveEnvironment()
	if err != nil || active != "production" {
		t.Fatalf("active after replacement = %q, %v", active, err)
	}

	out, err = executeEnv(t, factories, "env", "current")
	if err != nil || !strings.Contains(out, "production") {
		t.Fatalf("current after replacement = %q, %v", out, err)
	}
}

func TestRemovingActiveEnvironmentCanClearSelection(t *testing.T) {
	factories, _ := envTestFactories(t)

	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	out, err := executeEnv(t, factories, "env", "rm", "development", "--force", "--clear-active")
	if err != nil {
		t.Fatalf("rm with clear-active: %v\n%s", err, out)
	}
	if _, err := executeEnv(t, factories, "env", "current"); err == nil {
		t.Fatal("expected no-active-environment error")
	}
}

func TestEnvUseRejectsMissingEnvironment(t *testing.T) {
	factories, _ := envTestFactories(t)

	out, err := executeEnv(t, factories, "env", "use", "missing")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("use missing error = %v\n%s", err, out)
	}
	if _, err := loadGlobalConfig(factories); !errors.Is(err, config.ErrNotInitialized) {
		t.Fatalf("config should not be created: %v", err)
	}
}
