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

type incompatibleAgent struct{}

func (incompatibleAgent) Name() string { return "opencode" }

func (incompatibleAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"other"}, Images: image.Supported()}
}

func (incompatibleAgent) CheckAvailability(context.Context) error                        { return nil }
func (incompatibleAgent) Install(context.Context, sandbox.Sandbox) error                 { return nil }
func (incompatibleAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error { return nil }
func (incompatibleAgent) Launch(context.Context, sandbox.Sandbox, agent.LaunchOptions) error {
	return nil
}
func (incompatibleAgent) Version(context.Context, sandbox.Sandbox) (string, error) {
	return "v-test", nil
}

func TestRunnerRejectsIncompatibleAdaptersBeforeSavingConfig(t *testing.T) {
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", incompatibleAgent{}); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", fakeProvider{}); err != nil {
		t.Fatalf("register provider: %v", err)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	runner := New(agents, providers)
	runner.ConfigPath = path
	runner.Detect = func(context.Context) runtime.Report { return podmanReport(false) }

	var out strings.Builder
	_, err := runner.Run(context.Background(), strings.NewReader("\n\n\n"), &out)
	if err == nil || !strings.Contains(err.Error(), "does not declare support") {
		t.Fatalf("error = %v, want compatibility error", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("config should not be saved: %v", err)
	}
}
