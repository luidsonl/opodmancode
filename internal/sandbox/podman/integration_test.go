//go:build integration

package podman

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"opodmancode/internal/sandbox"
)

const integrationImage = "docker.io/library/debian:bookworm"

func requireIntegrationPodman(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("podman"); err != nil {
		t.Skip("podman is not installed")
	}
	image := os.Getenv("OPODMANCODE_TEST_IMAGE")
	if image == "" {
		image = integrationImage
	}
	if err := exec.Command("podman", "image", "exists", image).Run(); err != nil {
		t.Skipf("test image %s is not available: %v", image, err)
	}
}

func integrationLabels(name string) map[string]string {
	return map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   "integration-" + name,
		"environment-name": name,
		"version":          "1",
	}
}

func TestPodmanLifecycleIntegration(t *testing.T) {
	requireIntegrationPodman(t)
	image := os.Getenv("OPODMANCODE_TEST_IMAGE")
	if image == "" {
		image = integrationImage
	}

	ctx := context.Background()
	name := fmt.Sprintf("opodmancode-it-%d", time.Now().UnixNano())
	adapter := New()

	target, err := adapter.Create(ctx, sandbox.Config{
		Name:   name,
		Image:  image,
		Labels: integrationLabels(name),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.Remove(ctx, target.ID())
	})

	info, err := target.Inspect(ctx)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if info.Status != sandbox.StatusStopped {
		t.Fatalf("status after create = %s, want stopped", info.Status)
	}

	if err := target.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	info, err = target.Inspect(ctx)
	if err != nil || info.Status != sandbox.StatusRunning {
		t.Fatalf("status after start = %s, %v", info.Status, err)
	}

	var stdout bytes.Buffer
	if err := target.Exec(ctx, []string{"true"}, sandbox.ExecOptions{Stdout: &stdout, Stderr: &stdout}); err != nil {
		t.Fatalf("exec: %v", err)
	}

	if err := target.Stop(ctx); err != nil {
		t.Fatalf("stop: %v", err)
	}
	info, err = target.Inspect(ctx)
	if err != nil || info.Status != sandbox.StatusStopped {
		t.Fatalf("status after stop = %s, %v", info.Status, err)
	}

	if err := target.Restart(ctx); err != nil {
		t.Fatalf("restart: %v", err)
	}
	info, err = target.Inspect(ctx)
	if err != nil || info.Status != sandbox.StatusRunning {
		t.Fatalf("status after restart = %s, %v", info.Status, err)
	}

	if err := adapter.Remove(ctx, target.ID()); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := adapter.Attach(ctx, target.ID()); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("attach after remove = %v, want ErrNotFound", err)
	}
}

func TestPodmanStateVolumeSurvivesRecreationIntegration(t *testing.T) {
	requireIntegrationPodman(t)
	image := os.Getenv("OPODMANCODE_TEST_IMAGE")
	if image == "" {
		image = integrationImage
	}

	ctx := context.Background()
	name := fmt.Sprintf("opodmancode-volume-%d", time.Now().UnixNano())
	volume := name + "-state"
	labels := integrationLabels(name)
	labels["state-volume"] = volume
	config := sandbox.Config{
		Name:        name,
		Image:       image,
		Labels:      labels,
		StateVolume: volume,
	}
	adapter := New()

	first, err := adapter.Create(ctx, config)
	if err != nil {
		t.Fatalf("create first container: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.RemoveVolume(ctx, volume)
	})
	if err := first.Start(ctx); err != nil {
		t.Fatalf("start first container: %v", err)
	}
	var output bytes.Buffer
	if err := first.Exec(ctx, []string{"sh", "-c", "echo persisted > /state/marker"}, sandbox.ExecOptions{
		Stdout: &output,
		Stderr: &output,
	}); err != nil {
		t.Fatalf("write state: %v, output=%q", err, output.String())
	}
	if err := adapter.Remove(ctx, first.ID()); err != nil {
		t.Fatalf("remove first container: %v", err)
	}

	second, err := adapter.Create(ctx, config)
	if err != nil {
		t.Fatalf("create second container: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.Remove(ctx, second.ID())
	})
	if err := second.Start(ctx); err != nil {
		t.Fatalf("start second container: %v", err)
	}
	output.Reset()
	if err := second.Exec(ctx, []string{"cat", "/state/marker"}, sandbox.ExecOptions{
		Stdout: &output,
		Stderr: &output,
	}); err != nil {
		t.Fatalf("read state: %v, output=%q", err, output.String())
	}
	if !strings.Contains(output.String(), "persisted") {
		t.Fatalf("state file = %q, want persisted", output.String())
	}
}

func TestPodmanExecAndShellIntegration(t *testing.T) {
	requireIntegrationPodman(t)
	image := os.Getenv("OPODMANCODE_TEST_IMAGE")
	if image == "" {
		image = integrationImage
	}

	ctx := context.Background()
	name := fmt.Sprintf("opodmancode-io-%d", time.Now().UnixNano())
	adapter := New()

	target, err := adapter.Create(ctx, sandbox.Config{
		Name:   name,
		Image:  image,
		Labels: integrationLabels(name),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.Remove(ctx, target.ID())
	})
	if err := target.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	var execOut bytes.Buffer
	if err := target.Exec(ctx, []string{"echo", "exec-ok"}, sandbox.ExecOptions{
		Stdout: &execOut,
		Stderr: &execOut,
	}); err != nil {
		t.Fatalf("exec: %v", err)
	}
	if !strings.Contains(execOut.String(), "exec-ok") {
		t.Fatalf("exec output = %q", execOut.String())
	}

	var shellOut bytes.Buffer
	if err := target.Shell(ctx, sandbox.ShellOptions{
		Stdin:  strings.NewReader("echo shell-ok\nexit\n"),
		Stdout: &shellOut,
		Stderr: &shellOut,
	}); err != nil {
		t.Fatalf("shell: %v", err)
	}
	if !strings.Contains(shellOut.String(), "shell-ok") {
		t.Fatalf("shell output = %q", shellOut.String())
	}
}

func TestPodmanNeverManagesUnrelatedContainer(t *testing.T) {
	requireIntegrationPodman(t)
	image := os.Getenv("OPODMANCODE_TEST_IMAGE")
	if image == "" {
		image = integrationImage
	}

	name := fmt.Sprintf("opodmancode-unrelated-%d", time.Now().UnixNano())
	if err := exec.Command("podman", "create", "--name", name, image, "tail", "-f", "/dev/null").Run(); err != nil {
		t.Fatalf("create unrelated container: %v", err)
	}
	t.Cleanup(func() {
		_ = exec.Command("podman", "rm", "--force", name).Run()
	})

	adapter := New()
	if _, err := adapter.Attach(context.Background(), name); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("attach unrelated = %v, want ErrNotFound", err)
	}
	if err := adapter.Remove(context.Background(), name); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("remove unrelated = %v, want ErrNotFound", err)
	}

	out, err := exec.Command("podman", "container", "exists", name).CombinedOutput()
	if err != nil {
		t.Fatalf("unrelated container was modified: output=%q err=%v", out, err)
	}
}
