//go:build integration

package opencode_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"opodmancode/internal/agent"
	"opodmancode/internal/agent/opencode"
	"opodmancode/internal/image"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/sandbox/podman"
)

const defaultIntegrationImage = image.Debian

func integrationImage() string {
	if image := os.Getenv("OPODMANCODE_TEST_IMAGE"); image != "" {
		return image
	}
	return defaultIntegrationImage
}

func requirePodmanAndImage(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("podman"); err != nil {
		t.Skip("podman is not installed")
	}
	image := integrationImage()
	if err := exec.Command("podman", "image", "exists", image).Run(); err != nil {
		t.Skipf("test image %s is not available: %v", image, err)
	}
	return image
}

func TestOpenCodeInstallPersistsAcrossRestartIntegration(t *testing.T) {
	image := requirePodmanAndImage(t)
	ctx := context.Background()
	name := fmt.Sprintf("opodmancode-opencode-it-%d", time.Now().UnixNano())
	labels := map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   "opencode-integration",
		"environment-name": name,
		"version":          "1",
		"image":            image,
	}

	adapter := podman.New()
	target, err := adapter.Create(ctx, sandbox.Config{Name: name, Image: image, Labels: labels})
	if err != nil {
		t.Fatalf("create sandbox: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.Remove(ctx, target.ID())
	})
	if err := target.Start(ctx); err != nil {
		t.Fatalf("start sandbox: %v", err)
	}

	a := opencode.New()
	if err := a.Install(ctx, target); err != nil {
		t.Fatalf("install OpenCode: %v", err)
	}
	if err := a.Configure(ctx, target, agent.Config{Version: "latest"}); err != nil {
		t.Fatalf("configure OpenCode: %v", err)
	}
	stateEnv, ok := any(a).(agent.StateEnv)
	if !ok {
		t.Fatal("OpenCode adapter does not declare a state environment")
	}
	if !containsValue(stateEnv.Environment(), "HOME=/state/home") {
		t.Fatalf("adapter state env = %v", stateEnv.Environment())
	}

	before, err := a.Version(ctx, target)
	if err != nil {
		t.Fatalf("version after install: %v", err)
	}
	if before == "" {
		t.Fatal("empty version after install")
	}

	if err := target.Stop(ctx); err != nil {
		t.Fatalf("stop sandbox: %v", err)
	}
	if err := target.Start(ctx); err != nil {
		t.Fatalf("restart sandbox: %v", err)
	}
	after, err := a.Version(ctx, target)
	if err != nil {
		t.Fatalf("version after restart: %v", err)
	}
	if after != before {
		t.Fatalf("version after restart = %q, want %q", after, before)
	}
}

func containsValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestOpenCodeStateSurvivesRecreationIntegration(t *testing.T) {
	image := requirePodmanAndImage(t)
	ctx := context.Background()
	name := fmt.Sprintf("opodmancode-opencode-state-%d", time.Now().UnixNano())
	volume := name + "-state"
	labels := map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   name,
		"environment-name": name,
		"version":          "2",
		"image":            image,
		"state-volume":     volume,
	}
	config := sandbox.Config{Name: name, Image: image, Labels: labels, StateVolume: volume}
	adapter := podman.New()
	a := opencode.New()

	first, err := adapter.Create(ctx, config)
	if err != nil {
		t.Fatalf("create first sandbox: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.RemoveVolume(ctx, volume)
	})
	if err := first.Start(ctx); err != nil {
		t.Fatalf("start first sandbox: %v", err)
	}
	if err := a.Install(ctx, first); err != nil {
		t.Fatalf("install OpenCode: %v", err)
	}
	if err := a.Configure(ctx, first, agent.Config{Version: "latest"}); err != nil {
		t.Fatalf("configure OpenCode: %v", err)
	}
	marker := "/state/home/.config/opencode/integration.marker"
	if err := first.Exec(ctx, []string{"tee", marker}, sandbox.ExecOptions{
		Stdin: strings.NewReader("state-ok\n"),
	}); err != nil {
		t.Fatalf("write state marker: %v", err)
	}
	before, err := a.Version(ctx, first)
	if err != nil {
		t.Fatalf("version before recreation: %v", err)
	}
	if err := adapter.Remove(ctx, first.ID()); err != nil {
		t.Fatalf("remove first sandbox: %v", err)
	}

	second, err := adapter.Create(ctx, config)
	if err != nil {
		t.Fatalf("create recreated sandbox: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.Remove(ctx, second.ID())
	})
	if err := second.Start(ctx); err != nil {
		t.Fatalf("start recreated sandbox: %v", err)
	}
	after, err := a.Version(ctx, second)
	if err != nil {
		t.Fatalf("version after recreation: %v", err)
	}
	if after != before {
		t.Fatalf("version after recreation = %q, want %q", after, before)
	}
	var stdout bytes.Buffer
	if err := second.Exec(ctx, []string{"cat", marker}, sandbox.ExecOptions{Stdout: &stdout}); err != nil {
		t.Fatalf("read state marker: %v", err)
	}
	if !strings.Contains(stdout.String(), "state-ok") {
		t.Fatalf("state marker = %q, want state-ok", stdout.String())
	}
}
