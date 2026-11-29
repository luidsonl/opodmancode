package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVolumeCommandsAuthorizeListAndRevokePerEnvironment(t *testing.T) {
	factories, _ := envTestFactories(t)
	for _, name := range []string{"development", "production"} {
		if _, err := executeEnv(t, factories, "env", "create", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}
	project := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}

	out, err := executeEnv(t, factories, "volumes", "add", project, "--read-only")
	if err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	if !strings.Contains(out, project) || !strings.Contains(out, "/workspace/project") || !strings.Contains(out, "ro") {
		t.Fatalf("add output = %q", out)
	}

	out, err = executeEnv(t, factories, "volumes", "ls")
	if err != nil {
		t.Fatalf("ls: %v\n%s", err, out)
	}
	for _, want := range []string{"HOST", project, "/workspace/project", "ro"} {
		if !strings.Contains(out, want) {
			t.Fatalf("ls output %q does not contain %q", out, want)
		}
	}

	out, err = executeEnv(t, factories, "volumes", "ls", "--env", "production")
	if err != nil {
		t.Fatalf("ls override: %v\n%s", err, out)
	}
	if strings.Contains(out, project) {
		t.Fatalf("authorization leaked to another environment: %s", out)
	}

	out, err = executeEnv(t, factories, "volumes", "rm", project)
	if err != nil {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	out, err = executeEnv(t, factories, "volumes", "ls")
	if err != nil || strings.Contains(out, project) {
		t.Fatalf("authorization was not revoked: %q, %v", out, err)
	}
}

func TestVolumeCommandsRejectSensitiveAndOverlappingPaths(t *testing.T) {
	factories, _ := envTestFactories(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := filepath.Join(home, "projects", "api")
	if err := os.MkdirAll(filepath.Join(project, "child"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if _, err := executeEnv(t, factories, "volumes", "add", home); err == nil || !strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("home error = %v, want sensitive host path", err)
	}
	if _, err := executeEnv(t, factories, "volumes", "add", project); err != nil {
		t.Fatalf("add project: %v", err)
	}
	if _, err := executeEnv(t, factories, "volumes", "add", filepath.Join(project, "child")); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("overlap error = %v, want overlap", err)
	}
	if _, err := executeEnv(t, factories, "volumes", "add", project); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("duplicate error = %v, want overlap", err)
	}
}

func TestVolumeCommandsRequireEnvironment(t *testing.T) {
	factories, _ := envTestFactories(t)
	_, err := executeEnv(t, factories, "volumes", "ls")
	if err == nil || !strings.Contains(err.Error(), "config") {
		t.Fatalf("missing active environment error = %v", err)
	}
}
