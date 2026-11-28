package cmd

import (
	"bytes"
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

type setupFakeAgent struct{}

func (setupFakeAgent) Name() string { return "opencode" }

func (setupFakeAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman"}, Images: image.Supported()}
}

func (setupFakeAgent) CheckAvailability(context.Context) error                            { return nil }
func (setupFakeAgent) Install(context.Context, sandbox.Sandbox) error                     { return nil }
func (setupFakeAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error     { return nil }
func (setupFakeAgent) Launch(context.Context, sandbox.Sandbox, agent.LaunchOptions) error { return nil }
func (setupFakeAgent) Version(context.Context, sandbox.Sandbox) (string, error)           { return "v-test", nil }

type setupFakeProvider struct{}

func (setupFakeProvider) Name() string { return "podman" }

func (setupFakeProvider) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{Agents: []string{"opencode"}, Images: image.Supported()}
}

func (setupFakeProvider) CheckAvailability(context.Context) error { return nil }
func (setupFakeProvider) Create(context.Context, sandbox.Config) (sandbox.Sandbox, error) {
	return nil, nil
}
func (setupFakeProvider) Attach(context.Context, string) (sandbox.Sandbox, error) { return nil, nil }
func (setupFakeProvider) Remove(context.Context, string) error                    { return nil }

func (setupFakeProvider) EnsureVolume(context.Context, string, map[string]string) error { return nil }

func (setupFakeProvider) RemoveVolume(context.Context, string) error { return nil }

func setupTestFactories(t *testing.T, configPath string) appFactories {
	t.Helper()

	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", setupFakeAgent{}); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", setupFakeProvider{}); err != nil {
		t.Fatalf("register provider: %v", err)
	}

	return appFactories{
		agents:    func() (*registry.Registry[agent.Agent], error) { return agents, nil },
		providers: func() (*registry.Registry[sandbox.SandboxProvider], error) { return providers, nil },
		path:      func() (string, error) { return configPath, nil },
	}
}

func podmanOnlyReport() runtime.Report {
	return runtime.Report{Podman: runtime.Status{
		Name:      runtime.Podman,
		Installed: true,
		Version:   "podman version 5.0.0",
	}}
}

func TestInitCommandRunsWizardWithSupportedAdapters(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	factories := setupTestFactories(t, configPath)
	root := newRootCmd("v-test", factories)

	var out bytes.Buffer
	root.SetArgs([]string{"init"})
	root.SetIn(strings.NewReader("\n\n\n"))
	root.SetOut(&out)
	root.SetErr(&out)

	originalDetect := setupRuntimeDetect
	setupRuntimeDetect = func(context.Context) runtime.Report { return podmanOnlyReport() }
	t.Cleanup(func() { setupRuntimeDetect = originalDetect })

	if err := root.Execute(); err != nil {
		t.Fatalf("execute init: %v", err)
	}
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("config not saved: %v", err)
	}
	for _, want := range []string{"opencode", "podman", image.Debian, image.Alpine, "Setup complete"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output does not contain %q: %s", want, out.String())
		}
	}
}
