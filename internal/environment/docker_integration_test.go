//go:build integration && docker

package environment_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opodmancode/internal/agent"
	"opodmancode/internal/environment"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/sandbox/docker"
)

type dockerIntegrationAgent struct{}

func (dockerIntegrationAgent) Name() string { return "opencode" }
func (dockerIntegrationAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman", "docker"}, Images: image.Supported()}
}
func (dockerIntegrationAgent) CheckAvailability(context.Context) error { return nil }
func (dockerIntegrationAgent) Install(context.Context, sandbox.Sandbox) error {
	return nil
}
func (dockerIntegrationAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error {
	return nil
}
func (dockerIntegrationAgent) Launch(context.Context, sandbox.Sandbox, agent.LaunchOptions) error {
	return nil
}
func (dockerIntegrationAgent) Version(context.Context, sandbox.Sandbox) (string, error) {
	return "v-integration", nil
}

func requireDockerAndImage(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker is not installed")
	}
	if out, err := exec.Command("docker", "info", "--format", "{{.ServerVersion}}").CombinedOutput(); err != nil {
		t.Skipf("docker is installed but not available: %v: %s", err, strings.TrimSpace(string(out)))
	}
	imageName := image.Debian
	if override := os.Getenv("OPODMANCODE_TEST_IMAGE"); override != "" {
		imageName = override
	}
	if out, err := exec.Command("docker", "image", "inspect", imageName).CombinedOutput(); err != nil {
		t.Fatalf("docker integration image %s is not available: %v: %s; pull it or set OPODMANCODE_TEST_IMAGE", imageName, err, strings.TrimSpace(string(out)))
	}
	return imageName
}

func newDockerIntegrationManager(t *testing.T) *environment.Manager {
	t.Helper()
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", dockerIntegrationAgent{}); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("docker", docker.New()); err != nil {
		t.Fatalf("register provider: %v", err)
	}
	return &environment.Manager{
		Store:          environment.Store{Dir: filepath.Join(t.TempDir(), "environments")},
		Agents:         agents,
		Providers:      providers,
		ActiveProvider: "docker",
	}
}

func createDockerIntegrationEnvironment(t *testing.T, manager *environment.Manager, name, dir, imageName, network string) *environment.Config {
	t.Helper()
	cfg, err := manager.Create(context.Background(), environment.CreateOptions{
		Name: name, Directory: dir, Agent: "opencode", Provider: "docker", Image: imageName, Network: network,
	})
	if err != nil {
		t.Fatalf("create environment %s: %v", name, err)
	}
	t.Cleanup(func() {
		if _, err := os.Stat(filepath.Join(manager.Store.Dir, name+".json")); err == nil {
			_ = manager.Remove(context.Background(), name)
		}
	})
	return cfg
}

func dockerExecOutput(t *testing.T, target sandbox.Sandbox, command []string, workDir string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if err := target.Exec(context.Background(), command, sandbox.ExecOptions{
		WorkingDir: workDir, Stdout: &stdout, Stderr: &stderr,
	}); err != nil {
		t.Fatalf("exec %v: %v: %s", command, err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String())
}

// D-01, D-02, D-03, D-04: a Docker environment reuses one labelled persistent
// container, preserves container-local state across stop/start, maps descendants
// into /workspace, and records creation-time network mode without a state volume.
func TestDockerDirectoryEnvironmentLifecycleIntegration(t *testing.T) {
	imageName := requireDockerAndImage(t)
	ctx := context.Background()
	manager := newDockerIntegrationManager(t)
	project := t.TempDir()
	child := filepath.Join(project, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("create child directory: %v", err)
	}
	marker := filepath.Join(project, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep\n"), 0o600); err != nil {
		t.Fatalf("write host marker: %v", err)
	}
	name := fmt.Sprintf("di_otter_%d", time.Now().UnixNano())
	cfg := createDockerIntegrationEnvironment(t, manager, name, project, imageName, "default")

	for key, want := range map[string]string{
		"app": "opodmancode", "managed-by": "opodmancode",
		"environment-id": cfg.ID, "environment-name": cfg.Name,
		"directory": project, "workspace": "/workspace", "image": imageName, "network": "default",
	} {
		if got := cfg.Labels()[key]; got != want {
			t.Fatalf("label %s = %q, want %q", key, got, want)
		}
	}
	if strings.Contains(cfg.Labels()["mounts"], "/state") {
		t.Fatal("environment labels reference /state")
	}

	target, _, err := manager.EnsureRunning(ctx, name)
	if err != nil {
		t.Fatalf("ensure running: %v", err)
	}
	firstID := target.ID()
	reused, _, err := manager.EnsureRunning(ctx, name)
	if err != nil {
		t.Fatalf("reuse while running: %v", err)
	}
	if reused.ID() != firstID {
		t.Fatalf("reuse changed container id: %q -> %q", firstID, reused.ID())
	}
	if got := dockerExecOutput(t, target, []string{"pwd"}, "/workspace"); got != "/workspace" {
		t.Fatalf("root workdir = %q, want /workspace", got)
	}
	if got := dockerExecOutput(t, target, []string{"pwd"}, "/workspace/services/api"); got != "/workspace/services/api" {
		t.Fatalf("descendant workdir = %q", got)
	}
	if got := dockerExecOutput(t, target, []string{"cat", "/workspace/keep.txt"}, "/workspace"); got != "keep" {
		t.Fatalf("mounted marker = %q, want keep", got)
	}
	dockerExecOutput(t, target, []string{"touch", "/root/state-marker"}, "/workspace")

	if err := target.Stop(ctx); err != nil {
		t.Fatalf("stop: %v", err)
	}
	restarted, _, err := manager.EnsureRunning(ctx, name)
	if err != nil {
		t.Fatalf("reuse after stop: %v", err)
	}
	if restarted.ID() != firstID {
		t.Fatalf("container id changed: %q -> %q", firstID, restarted.ID())
	}
	dockerExecOutput(t, restarted, []string{"test", "-f", "/root/state-marker"}, "/workspace")

	hostName := fmt.Sprintf("di_fox_%d", time.Now().UnixNano())
	hostCfg := createDockerIntegrationEnvironment(t, manager, hostName, project, imageName, "host")
	if hostCfg.Sandbox.Network != "host" {
		t.Fatalf("host environment network = %q, want host", hostCfg.Sandbox.Network)
	}
	out, err := exec.Command("docker", "container", "inspect", "--format", "{{.HostConfig.NetworkMode}}", firstID).Output()
	if err != nil {
		t.Fatalf("inspect default network: %v", err)
	}
	// The environment records "default"; Docker reports its concrete default
	// network driver (normally "bridge") when no --network flag is supplied.
	if got := strings.TrimSpace(string(out)); got != "bridge" {
		t.Fatalf("default network mode = %q, want bridge", got)
	}
	hostTarget, _, err := manager.EnsureRunning(ctx, hostName)
	if err != nil {
		t.Fatalf("ensure host-network environment running: %v", err)
	}
	out, err = exec.Command("docker", "container", "inspect", "--format", "{{.HostConfig.NetworkMode}}", hostTarget.ID()).Output()
	if err != nil {
		t.Fatalf("inspect host network: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "host" {
		t.Fatalf("host network mode = %q, want host", got)
	}
}

// D-05: ownership mismatches are rejected and only the owned container is
// removed; unrelated containers and host files stay untouched.
func TestDockerOwnershipAndRemovalIntegration(t *testing.T) {
	imageName := requireDockerAndImage(t)
	ctx := context.Background()
	manager := newDockerIntegrationManager(t)
	project := t.TempDir()
	marker := filepath.Join(project, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep\n"), 0o600); err != nil {
		t.Fatalf("write host marker: %v", err)
	}
	name := fmt.Sprintf("di_panda_%d", time.Now().UnixNano())
	cfg := createDockerIntegrationEnvironment(t, manager, name, project, imageName, "default")
	target, _, err := manager.EnsureRunning(ctx, name)
	if err != nil {
		t.Fatalf("ensure running: %v", err)
	}

	wrongLabels := cfg.Labels()
	wrongLabels["environment-id"] = "different-id"
	if err := docker.New().Remove(ctx, target.ID(), wrongLabels); !errors.Is(err, sandbox.ErrOwnershipMismatch) {
		t.Fatalf("mismatched remove error = %v, want ErrOwnershipMismatch", err)
	}
	if out, err := exec.Command("docker", "container", "inspect", target.ID()).CombinedOutput(); err != nil {
		t.Fatalf("mismatched container was changed: %v: %s", err, out)
	}

	unrelatedName := fmt.Sprintf("di_unrelated_%d", time.Now().UnixNano())
	if out, err := exec.Command("docker", "create", "--name", unrelatedName, imageName, "tail", "-f", "/dev/null").CombinedOutput(); err != nil {
		t.Fatalf("create unrelated container: %v: %s", err, out)
	}
	t.Cleanup(func() { _, _ = exec.Command("docker", "container", "rm", "--force", unrelatedName).CombinedOutput() })

	if err := manager.Remove(ctx, name); err != nil {
		t.Fatalf("remove environment: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("host marker was changed: %v", err)
	}
	if out, err := exec.Command("docker", "container", "inspect", unrelatedName).CombinedOutput(); err != nil {
		t.Fatalf("unrelated container was removed: %v: %s", err, out)
	}
	if out, err := exec.Command("docker", "container", "inspect", target.ID()).CombinedOutput(); err == nil {
		t.Fatalf("owned container was not removed: %s", out)
	}
}
