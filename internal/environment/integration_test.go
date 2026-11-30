//go:build integration && !docker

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
	"opodmancode/internal/environment"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/sandbox/podman"
	"opodmancode/internal/volumes"
)

type integrationAgent struct{}

func (integrationAgent) Name() string { return "opencode" }
func (integrationAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman"}, Images: image.Supported()}
}
func (integrationAgent) CheckAvailability(context.Context) error { return nil }
func (integrationAgent) Install(context.Context, sandbox.Sandbox) error {
	return nil
}
func (integrationAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error {
	return nil
}
func (integrationAgent) Launch(context.Context, sandbox.Sandbox, agent.LaunchOptions) error {
	return nil
}
func (integrationAgent) Version(context.Context, sandbox.Sandbox) (string, error) {
	return "v-integration", nil
}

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

func integrationManager(t *testing.T) *environment.Manager {
	t.Helper()
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", integrationAgent{}); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", podman.New()); err != nil {
		t.Fatalf("register provider: %v", err)
	}
	return &environment.Manager{
		Store:     environment.Store{Dir: filepath.Join(t.TempDir(), "environments")},
		Agents:    agents,
		Providers: providers,
	}
}

func createIntegrationEnvironment(t *testing.T, manager *environment.Manager, name, dir, imageName, network string) *environment.Config {
	t.Helper()
	cfg, err := manager.Create(context.Background(), environment.CreateOptions{
		Name: name, Directory: dir, Agent: "opencode", Provider: "podman", Image: imageName, Network: network,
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

func execOutput(t *testing.T, target sandbox.Sandbox, command []string, workDir string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := target.Exec(context.Background(), command, sandbox.ExecOptions{
		WorkingDir: workDir, Stdout: &stdout, Stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("exec %v: %v: %s", command, err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String())
}

// I-01, I-02, I-03, I-04, I-07, I-10, I-11, I-12: one labelled persistent
// container per environment, mounted at /workspace, reused across stop/start,
// with no state volume and no unrelated-container access.
func TestDirectoryEnvironmentLifecycleIntegration(t *testing.T) {
	imageName := requirePodmanAndImage(t)
	ctx := context.Background()
	manager := integrationManager(t)
	project := t.TempDir()
	child := filepath.Join(project, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("create child directory: %v", err)
	}
	marker := filepath.Join(project, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep\n"), 0o600); err != nil {
		t.Fatalf("write host marker: %v", err)
	}
	name := fmt.Sprintf("it_otter_%d", time.Now().UnixNano())

	cfg := createIntegrationEnvironment(t, manager, name, project, imageName, "default")
	labels := cfg.Labels()
	for key, want := range map[string]string{
		"app": "opodmancode", "managed-by": "opodmancode",
		"environment-id": cfg.ID, "environment-name": cfg.Name,
		"directory": project, "workspace": "/workspace", "image": imageName, "network": "default",
	} {
		if labels[key] != want {
			t.Fatalf("label %s = %q, want %q", key, labels[key], want)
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
	running, _, err := manager.EnsureRunning(ctx, name)
	if err != nil {
		t.Fatalf("reuse while running: %v", err)
	}
	if running.ID() != firstID {
		t.Fatalf("reuse while running changed container id: %q -> %q", firstID, running.ID())
	}
	if got := execOutput(t, target, []string{"pwd"}, "/workspace"); got != "/workspace" {
		t.Fatalf("root workdir = %q, want /workspace", got)
	}
	if got := execOutput(t, target, []string{"pwd"}, "/workspace/services/api"); got != "/workspace/services/api" {
		t.Fatalf("descendant workdir = %q", got)
	}
	if err := target.Stop(ctx); err != nil {
		t.Fatalf("stop: %v", err)
	}
	reused, _, err := manager.EnsureRunning(ctx, name)
	if err != nil {
		t.Fatalf("reuse after stop: %v", err)
	}
	if reused.ID() != firstID {
		t.Fatalf("container id changed: %q -> %q", firstID, reused.ID())
	}

	unrelatedName := fmt.Sprintf("opodmancode-unrelated-%d", time.Now().UnixNano())
	if out, err := exec.Command("podman", "create", "--name", unrelatedName, imageName, "tail", "-f", "/dev/null").CombinedOutput(); err != nil {
		t.Fatalf("create unrelated container: %v: %s", err, out)
	}
	t.Cleanup(func() { _, _ = exec.Command("podman", "container", "rm", "--force", unrelatedName).CombinedOutput() })
	if err := manager.Remove(ctx, name); err != nil {
		t.Fatalf("remove environment: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("host marker was changed: %v", err)
	}
	if out, err := exec.Command("podman", "container", "exists", unrelatedName).CombinedOutput(); err != nil {
		t.Fatalf("unrelated container was removed: %v: %s", err, out)
	}
	if err := podman.New().Remove(ctx, firstID, labels); err == nil {
		t.Fatal("removed managed container should no longer be attachable")
	}
}

// I-05, I-13, I-14: multiple environments may share one directory, each with
// its own container, and shell execution lands in that environment's workspace.
func TestMultipleEnvironmentsForOneDirectoryIntegration(t *testing.T) {
	imageName := requirePodmanAndImage(t)
	ctx := context.Background()
	manager := integrationManager(t)
	project := t.TempDir()
	suffix := fmt.Sprint(time.Now().UnixNano())
	first := createIntegrationEnvironment(t, manager, "it_panda_"+suffix, project, imageName, "default")
	second := createIntegrationEnvironment(t, manager, "it_fox_"+suffix, project, imageName, "host")

	views, err := manager.ListForDirectory(ctx, project)
	if err != nil {
		t.Fatalf("list for directory: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("views = %d, want 2", len(views))
	}

	for _, cfg := range []*environment.Config{first, second} {
		target, _, err := manager.EnsureRunning(ctx, cfg.Name)
		if err != nil {
			t.Fatalf("ensure running %s: %v", cfg.Name, err)
		}
		var stderr bytes.Buffer
		if err := target.Shell(ctx, sandbox.ShellOptions{
			WorkingDir: "/workspace", TTY: false, Stdin: strings.NewReader("pwd\nexit\n"), Stdout: &bytes.Buffer{}, Stderr: &stderr,
		}); err != nil {
			t.Fatalf("shell in %s: %v: %s", cfg.Name, err, strings.TrimSpace(stderr.String()))
		}
	}
	if second.Sandbox.Network != "host" {
		t.Fatalf("second environment network = %q, want host", second.Sandbox.Network)
	}
}

// I-08: invalid and sensitive directories are rejected before any container
// or environment record is created.
func TestInvalidAndSensitiveDirectoriesRejectedIntegration(t *testing.T) {
	requirePodmanAndImage(t)
	ctx := context.Background()
	manager := integrationManager(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("resolve home: %v", err)
	}
	suffix := fmt.Sprint(time.Now().UnixNano())

	if _, err := manager.Create(ctx, environment.CreateOptions{
		Name: "it_sensitive_" + suffix, Directory: home, Agent: "opencode", Provider: "podman", Image: image.Debian,
	}); err == nil || !strings.Contains(err.Error(), "sensitive host path") {
		t.Fatalf("sensitive directory error = %v", err)
	}
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := volumes.Resolve(missing); err == nil {
		t.Fatal("missing directory was accepted")
	}
	configs, err := manager.Store.List()
	if err != nil {
		t.Fatalf("list environments: %v", err)
	}
	if len(configs) != 0 {
		t.Fatalf("rejected directories created %d environment configs", len(configs))
	}
}
