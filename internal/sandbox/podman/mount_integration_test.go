//go:build integration

package podman

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opodmancode/internal/sandbox"
	"opodmancode/internal/volumes"
)

func mountIntegrationImage() string {
	if image := os.Getenv("OPODMANCODE_TEST_IMAGE"); image != "" {
		return image
	}
	return integrationImage
}

// I-07: an explicitly authorized directory is visible at its policy target.
func TestPodmanAuthorizedMountIntegration(t *testing.T) {
	requireIntegrationPodman(t)
	ctx := context.Background()
	host := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(host, 0o755); err != nil {
		t.Fatalf("mkdir host directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(host, "marker"), []byte("mounted\n"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	mount, err := volumes.Authorize(nil, host, volumes.ModeReadOnly)
	if err != nil {
		t.Fatalf("authorize mount: %v", err)
	}

	name := fmt.Sprintf("opodmancode-mount-it-%d", time.Now().UnixNano())
	adapter := New()
	target, err := adapter.Create(ctx, sandbox.Config{
		Name:   name,
		Image:  mountIntegrationImage(),
		Labels: integrationLabels(name),
		Mounts: []sandbox.Mount{mount},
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

	var stdout bytes.Buffer
	if err := target.Exec(ctx, []string{"cat", mount.Target + "/marker"}, sandbox.ExecOptions{
		Stdout: &stdout,
		Stderr: &stdout,
	}); err != nil {
		t.Fatalf("read mounted marker: %v\n%s", err, stdout.String())
	}
	if strings.TrimSpace(stdout.String()) != "mounted" {
		t.Fatalf("mounted marker = %q, want mounted", stdout.String())
	}
}

// I-08: a directory with no authorization is rejected before any sandbox is
// touched, and an existing sandbox has no access to its contents.
func TestPodmanUnauthorizedMountRejectedIntegration(t *testing.T) {
	requireIntegrationPodman(t)
	ctx := context.Background()
	host := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(host, 0o755); err != nil {
		t.Fatalf("mkdir host directory: %v", err)
	}
	if _, err := volumes.Resolve(nil, host); !errors.Is(err, volumes.ErrUnauthorized) {
		t.Fatalf("resolve without authorization = %v, want ErrUnauthorized", err)
	}

	name := fmt.Sprintf("opodmancode-no-mount-it-%d", time.Now().UnixNano())
	adapter := New()
	target, err := adapter.Create(ctx, sandbox.Config{
		Name:   name,
		Image:  mountIntegrationImage(),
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

	var output bytes.Buffer
	if err := target.Exec(ctx, []string{"cat", "/workspace/project/marker"}, sandbox.ExecOptions{
		Stdout: &output,
		Stderr: &output,
	}); err == nil {
		t.Fatalf("unauthorized directory was mounted: %s", output.String())
	}
}
