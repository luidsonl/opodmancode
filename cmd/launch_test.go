package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/sandbox"
)

func launchProject(t *testing.T, name string) string {
	t.Helper()
	project := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	return project
}

func TestLaunchUsesActiveEnvironmentAndAuthorizedWorkingDir(t *testing.T) {
	factories, provider, agentInstance := envTestFactoriesWithAgent(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}
	project := launchProject(t, "project")
	if _, err := executeEnv(t, factories, "volumes", "add", project); err != nil {
		t.Fatalf("authorize: %v", err)
	}

	stdin := strings.NewReader("launch input")
	out, err := executeExecution(t, factories, stdin, project)
	if err != nil {
		t.Fatalf("launch: %v\n%s", err, out)
	}
	if len(agentInstance.launches) != 1 {
		t.Fatalf("launches = %v", agentInstance.launches)
	}
	options := agentInstance.launches[0]
	if options.WorkingDir != "/workspace/project" {
		t.Fatalf("working dir = %q, want /workspace/project", options.WorkingDir)
	}
	if options.TTY || options.Stdin != stdin || options.Stdout == nil || options.Stderr == nil {
		t.Fatalf("stdio/TTY not forwarded: %+v", options)
	}
	if provider.sandboxes[environmentContainerName("development")] == nil {
		t.Fatal("active environment sandbox was not created")
	}
}

func TestLaunchDotUsesAuthorizedCurrentDirectory(t *testing.T) {
	factories, _, agentInstance := envTestFactoriesWithAgent(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}
	project := launchProject(t, "project")
	t.Chdir(project)
	if _, err := executeEnv(t, factories, "volumes", "add", project); err != nil {
		t.Fatalf("authorize: %v", err)
	}

	out, err := executeExecution(t, factories, strings.NewReader(""), ".")
	if err != nil {
		t.Fatalf("launch: %v\n%s", err, out)
	}
	if len(agentInstance.launches) != 1 || agentInstance.launches[0].WorkingDir != "/workspace/project" {
		t.Fatalf("launches = %v", agentInstance.launches)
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
	project := launchProject(t, "project")
	if _, err := executeEnv(t, factories, "volumes", "add", project, "--env", "production"); err != nil {
		t.Fatalf("authorize production: %v", err)
	}

	out, err := executeExecution(t, factories, strings.NewReader(""), "--env", "production", project)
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
	if development == nil || development.status != sandbox.StatusStopped {
		t.Fatalf("active sandbox state after --env override = %+v, want stopped", development)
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

func TestLaunchRejectsUnauthorizedDirectory(t *testing.T) {
	factories, provider, agentInstance := envTestFactoriesWithAgent(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}
	project := launchProject(t, "project")

	out, err := executeExecution(t, factories, strings.NewReader(""), project)
	if err == nil || !strings.Contains(err.Error(), "volumes add") {
		t.Fatalf("unauthorized launch error = %v\n%s", err, out)
	}
	if target := provider.sandboxes[environmentContainerName("development")]; target == nil || target.status != sandbox.StatusStopped {
		t.Fatalf("sandbox state after unauthorized launch = %+v, want stopped", target)
	}
	if len(agentInstance.launches) != 0 {
		t.Fatalf("agent was launched for an unauthorized directory: %v", agentInstance.launches)
	}
}
