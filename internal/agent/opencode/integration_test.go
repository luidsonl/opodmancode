//go:build integration && !docker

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

func requirePodmanAndImage(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("podman"); err != nil {
		t.Skip("podman is not installed")
	}
	if out, err := exec.Command("podman", "info", "--format", "{{.Version.Version}}").CombinedOutput(); err != nil {
		t.Skipf("podman is installed but not available: %v: %s", err, strings.TrimSpace(string(out)))
	}
	imageName := image.Debian
	if override := os.Getenv("OPODMANCODE_TEST_IMAGE"); override != "" {
		imageName = override
	}
	if err := exec.Command("podman", "image", "exists", imageName).Run(); err != nil {
		t.Fatalf("podman integration image %s is not available: %v; pull it or set OPODMANCODE_TEST_IMAGE", imageName, err)
	}
	return imageName
}

// I-06: OpenCode installs into the container writable layer and survives
// stop/start. There is no state volume and no /state mount (ADR-0006).
func TestOpenCodeInstallPersistsAcrossStopStartIntegration(t *testing.T) {
	imageName := requirePodmanAndImage(t)
	ctx := context.Background()
	name := fmt.Sprintf("opodmancode-opencode-it-%d", time.Now().UnixNano())
	labels := map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   name,
		"environment-name": name,
		"version":          "3",
		"agent":            "opencode",
		"provider":         "podman",
		"image":            imageName,
		"network":          "default",
	}

	adapter := podman.New()
	target, err := adapter.Create(ctx, sandbox.Config{
		Name: name, Image: imageName, Labels: labels, Network: "default",
	})
	if err != nil {
		t.Fatalf("create sandbox: %v", err)
	}
	t.Cleanup(func() { _ = adapter.Remove(ctx, target.ID(), labels) })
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

	envProvider, ok := any(a).(agent.EnvProvider)
	if !ok {
		t.Fatal("OpenCode adapter does not declare a process environment")
	}
	if !containsValue(envProvider.Environment(), "HOME=/root") || containsValue(envProvider.Environment(), "/state") {
		t.Fatalf("adapter environment = %v, want container-local paths without /state", envProvider.Environment())
	}

	marker := "/root/.config/opencode/integration.marker"
	if err := target.Exec(ctx, []string{"tee", marker}, sandbox.ExecOptions{
		Stdin: strings.NewReader("state-ok\n"),
	}); err != nil {
		t.Fatalf("write state marker: %v", err)
	}

	before, err := a.Version(ctx, target)
	if err != nil || before == "" {
		t.Fatalf("version after install = %q, err = %v", before, err)
	}
	if err := target.Stop(ctx); err != nil {
		t.Fatalf("stop sandbox: %v", err)
	}
	if err := target.Start(ctx); err != nil {
		t.Fatalf("start sandbox again: %v", err)
	}
	after, err := a.Version(ctx, target)
	if err != nil || after != before {
		t.Fatalf("version after restart = %q, err = %v, want %q", after, err, before)
	}
	var stdout bytes.Buffer
	if err := target.Exec(ctx, []string{"cat", marker}, sandbox.ExecOptions{Stdout: &stdout}); err != nil {
		t.Fatalf("read state marker: %v", err)
	}
	if !strings.Contains(stdout.String(), "state-ok") {
		t.Fatalf("state marker = %q, want state-ok", stdout.String())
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
