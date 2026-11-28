//go:build integration

package opencode_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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
