package cmd

import (
	"strings"
	"testing"

	"opodmancode/internal/sandbox"
)

func TestLaunchUsesActiveEnvironmentAndForwardsWorkingDir(t *testing.T) {
	factories, provider, agentInstance := envTestFactoriesWithAgent(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	stdin := strings.NewReader("launch input")
	out, err := executeExecution(t, factories, stdin, ".")
	if err != nil {
		t.Fatalf("launch: %v\n%s", err, out)
	}
	if len(agentInstance.launches) != 1 {
		t.Fatalf("launches = %v", agentInstance.launches)
	}
	options := agentInstance.launches[0]
	if options.WorkingDir != "/workspace" {
		t.Fatalf("working dir = %q, want /workspace", options.WorkingDir)
	}
	if options.TTY || options.Stdin != stdin || options.Stdout == nil || options.Stderr == nil {
		t.Fatalf("stdio/TTY not forwarded: %+v", options)
	}
	if provider.sandboxes[environmentContainerName("development")] == nil {
		t.Fatal("active environment sandbox was not created")
	}
}

func TestLaunchEnvOverrideIsOneCommandOnly(t *testing.T) {
	factories, provider, _ := envTestFactoriesWithAgent(t)
	for _, name := range []string{"development", "production"} {
		if _, err := executeEnv(t, factories, "env", "create", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	out, err := executeExecution(t, factories, strings.NewReader(""), "--env", "production", "/project")
	if err != nil {
		t.Fatalf("launch override: %v\n%s", err, out)
	}
	production := provider.sandboxes[environmentContainerName("production")]
	if production == nil {
		t.Fatal("override environment sandbox was not created")
	}
	if production.status != sandbox.StatusRunning {
		t.Fatalf("override sandbox status = %s, want running", production.status)
	}
	development := provider.sandboxes[environmentContainerName("development")]
	if development == nil {
		t.Fatal("active environment sandbox was not created")
	}
	if development.status != sandbox.StatusStopped {
		t.Fatalf("active sandbox status = %s, want stopped", development.status)
	}

	out, err = executeEnv(t, factories, "env", "current")
	if err != nil || !strings.Contains(out, "development") {
		t.Fatalf("active environment changed = %q, %v", out, err)
	}
}

func TestLaunchRejectsRelativePathAndMissingEnvironment(t *testing.T) {
	factories, _, _ := envTestFactoriesWithAgent(t)

	out, err := executeExecution(t, factories, strings.NewReader(""), "project")
	if err == nil || !strings.Contains(err.Error(), "volumes add") {
		t.Fatalf("relative path error = %v\n%s", err, out)
	}

	out, err = executeExecution(t, factories, strings.NewReader(""), ".")
	if err == nil || !strings.Contains(err.Error(), "config") {
		t.Fatalf("missing environment error = %v\n%s", err, out)
	}
}
