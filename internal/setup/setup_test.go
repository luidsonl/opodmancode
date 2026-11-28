package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/agent"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/runtime"
	"opodmancode/internal/sandbox"
)

type fakeAgent struct{}

func (fakeAgent) Name() string { return "opencode" }

func (fakeAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman"}, Images: image.Supported()}
}

func (fakeAgent) CheckAvailability(context.Context) error { return nil }

func (fakeAgent) Install(context.Context, sandbox.Sandbox) error { return nil }

func (fakeAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error { return nil }

func (fakeAgent) Launch(context.Context, sandbox.Sandbox, agent.LaunchOptions) error { return nil }

func (fakeAgent) Version(context.Context, sandbox.Sandbox) (string, error) { return "v-test", nil }

type fakeProvider struct{}

func (fakeProvider) Name() string { return "podman" }

func (fakeProvider) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{Agents: []string{"opencode"}, Images: image.Supported()}
}

func (fakeProvider) CheckAvailability(context.Context) error { return nil }

func (fakeProvider) Create(context.Context, sandbox.Config) (sandbox.Sandbox, error) {
	return nil, nil
}

func (fakeProvider) Attach(context.Context, string) (sandbox.Sandbox, error) { return nil, nil }

func (fakeProvider) Remove(context.Context, string) error { return nil }

func (fakeProvider) EnsureVolume(context.Context, string, map[string]string) error { return nil }

func (fakeProvider) RemoveVolume(context.Context, string) error { return nil }

func testRunner(t *testing.T, report runtime.Report) (*Runner, string) {
	t.Helper()

	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", fakeAgent{}); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", fakeProvider{}); err != nil {
		t.Fatalf("register provider: %v", err)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	runner := New(agents, providers)
	runner.ConfigPath = path
	runner.Detect = func(context.Context) runtime.Report { return report }
	return runner, path
}

func podmanReport(withDocker bool) runtime.Report {
	report := runtime.Report{
		Podman: runtime.Status{
			Name:      runtime.Podman,
			Installed: true,
			Version:   "podman version 5.0.0",
		},
	}
	if withDocker {
		report.Docker = runtime.Status{
			Name:      runtime.Docker,
			Installed: true,
			Version:   "Docker version 27.0.0",
		}
	}
	return report
}

func TestRunSavesConfigAndShowsOnlySupportedChoices(t *testing.T) {
	runner, path := testRunner(t, podmanReport(true))
	var out strings.Builder

	cfg, err := runner.Run(context.Background(), strings.NewReader("\n\n\n"), &out)
	if err != nil {
		t.Fatalf("run setup: %v", err)
	}
	if cfg.Version != 1 {
		t.Fatalf("config version = %d, want 1", cfg.Version)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config was not saved: %v", err)
	}

	text := out.String()
	for _, want := range []string{"opencode", "podman", image.Debian, image.Alpine} {
		if !strings.Contains(text, want) {
			t.Fatalf("output does not contain %q: %s", want, text)
		}
	}
	for _, unsupported := range []string{"docker)", "docker]", "claude"} {
		if strings.Contains(text, unsupported) {
			t.Fatalf("output contains unsupported choice %q: %s", unsupported, text)
		}
	}
	if !strings.Contains(text, "Docker: detected but unsupported") {
		t.Fatalf("docker diagnostic missing: %s", text)
	}
}

func TestRunRejectsUnsupportedChoice(t *testing.T) {
	runner, _ := testRunner(t, podmanReport(false))
	var out strings.Builder

	_, err := runner.Run(context.Background(), strings.NewReader("docker\n"), &out)
	if err == nil || !strings.Contains(err.Error(), "unsupported agent") {
		t.Fatalf("error = %v, want unsupported agent", err)
	}
}

func TestRunFailsWhenPodmanIsMissing(t *testing.T) {
	report := runtime.Report{Docker: runtime.Status{
		Name:      runtime.Docker,
		Installed: true,
		Version:   "Docker version 27.0.0",
	}}
	runner, path := testRunner(t, report)
	var out strings.Builder

	_, err := runner.Run(context.Background(), strings.NewReader("\n\n\n"), &out)
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("error = %v, want unsupported-docker runtime failure", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("config should not be saved after failed setup: %v", err)
	}
}

func TestEnsureConfigSkipsExistingConfig(t *testing.T) {
	runner, path := testRunner(t, runtime.Report{})
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	runner.Detect = func(context.Context) runtime.Report {
		t.Fatal("detect should not run when config exists")
		return runtime.Report{}
	}

	if err := EnsureConfig(context.Background(), runner, strings.NewReader(""), &strings.Builder{}); err != nil {
		t.Fatalf("ensure config: %v", err)
	}
}
