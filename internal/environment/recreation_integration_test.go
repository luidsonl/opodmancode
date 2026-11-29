//go:build integration

package environment_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opodmancode/internal/agent"
	"opodmancode/internal/agent/opencode"
	"opodmancode/internal/environment"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/sandbox/podman"
)

func requireRecreationPodman(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("podman"); err != nil {
		t.Skip("podman is not installed")
	}
	if err := exec.Command("podman", "image", "exists", image.Debian).Run(); err != nil {
		t.Skipf("test image %s is not available: %v", image.Debian, err)
	}
}

// I-12/I-13: consent is required, the state volume and host data survive,
// writable-layer data outside /state is lost, and unrelated containers remain.
func TestRecreationPreservesStateWithConsentIntegration(t *testing.T) {
	requireRecreationPodman(t)
	ctx := context.Background()
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", opencode.New()); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	adapter := podman.New()
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", adapter); err != nil {
		t.Fatalf("register provider: %v", err)
	}
	manager := &environment.Manager{
		Store:     environment.Store{Dir: filepath.Join(t.TempDir(), "environments")},
		Agents:    agents,
		Providers: providers,
	}

	name := fmt.Sprintf("it-recreate-%d", time.Now().UnixNano())
	cfg, err := manager.Create(ctx, name, "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	t.Cleanup(func() {
		_ = manager.Remove(ctx, name)
	})

	unrelatedName := name + "-unrelated"
	unrelated, err := adapter.Create(ctx, sandbox.Config{
		Name:  unrelatedName,
		Image: image.Debian,
		Labels: map[string]string{
			"app":              "opodmancode",
			"managed-by":       "opodmancode",
			"environment-id":   name + "-other",
			"environment-name": unrelatedName,
			"version":          fmt.Sprintf("%d", environment.Version),
		},
	})
	if err != nil {
		t.Fatalf("create unrelated container: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.Remove(ctx, unrelated.ID())
	})

	target, err := adapter.Attach(ctx, cfg.Sandbox.ContainerName)
	if err != nil {
		t.Fatalf("attach sandbox: %v", err)
	}
	if err := target.Start(ctx); err != nil {
		t.Fatalf("start sandbox: %v", err)
	}
	if err := target.Exec(ctx, []string{"tee", "/state/marker"}, sandbox.ExecOptions{
		Stdin: strings.NewReader("state-ok\n"),
	}); err != nil {
		t.Fatalf("write state marker: %v", err)
	}
	if err := target.Exec(ctx, []string{"tee", "/tmp/writable-marker"}, sandbox.ExecOptions{
		Stdin: strings.NewReader("writable-ok\n"),
	}); err != nil {
		t.Fatalf("write writable-layer marker: %v", err)
	}
	before, err := target.Inspect(ctx)
	if err != nil {
		t.Fatalf("inspect sandbox: %v", err)
	}

	project := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	if err := os.WriteFile(filepath.Join(project, "host-marker"), []byte("host-ok\n"), 0o644); err != nil {
		t.Fatalf("write host marker: %v", err)
	}
	if _, err := manager.AddVolume(name, project, "ro"); err != nil {
		t.Fatalf("authorize mount: %v", err)
	}

	plan, err := manager.Recreate(ctx, name, "", false)
	if err != nil {
		t.Fatalf("recreation plan: %v", err)
	}
	for _, want := range []string{"/state", "preserved", "lost", "writable layer", project} {
		if !strings.Contains(plan.Summary(), want) {
			t.Fatalf("consent plan %q does not contain %q", plan.Summary(), want)
		}
	}
	unchanged, err := adapter.Attach(ctx, cfg.Sandbox.ContainerName)
	if err != nil {
		t.Fatalf("attach after declined plan: %v", err)
	}
	info, err := unchanged.Inspect(ctx)
	if err != nil || info.ID != before.ID || info.Status != sandbox.StatusRunning {
		t.Fatalf("sandbox changed without consent: %+v, %v", info, err)
	}

	if _, err := manager.Recreate(ctx, name, "", true); err != nil {
		t.Fatalf("recreate: %v", err)
	}
	recreated, err := adapter.Attach(ctx, cfg.Sandbox.ContainerName)
	if err != nil {
		t.Fatalf("attach recreated sandbox: %v", err)
	}
	info, err = recreated.Inspect(ctx)
	if err != nil {
		t.Fatalf("inspect recreated sandbox: %v", err)
	}
	if info.ID == before.ID {
		t.Fatal("recreation reused the old container")
	}
	if err := recreated.Start(ctx); err != nil {
		t.Fatalf("start recreated sandbox: %v", err)
	}

	var stdout bytes.Buffer
	if err := recreated.Exec(ctx, []string{"cat", "/state/marker"}, sandbox.ExecOptions{Stdout: &stdout}); err != nil {
		t.Fatalf("read state marker: %v", err)
	}
	if strings.TrimSpace(stdout.String()) != "state-ok" {
		t.Fatalf("state marker = %q, want state-ok", stdout.String())
	}

	stdout.Reset()
	if err := recreated.Exec(ctx, []string{"cat", "/workspace/project/host-marker"}, sandbox.ExecOptions{Stdout: &stdout}); err != nil {
		t.Fatalf("read host marker: %v", err)
	}
	if strings.TrimSpace(stdout.String()) != "host-ok" {
		t.Fatalf("host marker = %q, want host-ok", stdout.String())
	}

	stdout.Reset()
	if err := recreated.Exec(ctx, []string{"cat", "/tmp/writable-marker"}, sandbox.ExecOptions{
		Stdout: &stdout,
		Stderr: &stdout,
	}); err == nil {
		t.Fatalf("writable-layer data survived recreation: %s", stdout.String())
	}

	if _, err := adapter.Attach(ctx, unrelated.ID()); err != nil {
		t.Fatalf("unrelated container was touched: %v", err)
	}
}
