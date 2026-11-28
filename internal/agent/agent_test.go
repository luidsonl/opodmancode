package agent

import (
	"context"
	"testing"

	"opodmancode/internal/sandbox"
)

type fakeSandbox struct {
	commands [][]string
}

func (f *fakeSandbox) ID() string { return "sandbox-1" }

func (f *fakeSandbox) Inspect(context.Context) (sandbox.Info, error) {
	return sandbox.Info{ID: f.ID(), Status: sandbox.StatusRunning}, nil
}

func (f *fakeSandbox) Start(context.Context) error   { return nil }
func (f *fakeSandbox) Stop(context.Context) error    { return nil }
func (f *fakeSandbox) Restart(context.Context) error { return nil }

func (f *fakeSandbox) Exec(_ context.Context, command []string, _ sandbox.ExecOptions) error {
	f.commands = append(f.commands, command)
	return nil
}

func (f *fakeSandbox) Shell(context.Context, sandbox.ShellOptions) error { return nil }

type fakeAgent struct{}

func (fakeAgent) Name() string { return "fake-agent" }

func (fakeAgent) Capabilities() Capabilities {
	return Capabilities{Providers: []string{"fake-provider"}, Images: []string{"image:tag"}}
}

func (fakeAgent) CheckAvailability(context.Context) error { return nil }

func (fakeAgent) Install(_ context.Context, target sandbox.Sandbox) error {
	return target.Exec(context.Background(), []string{"install", "fake-agent"}, sandbox.ExecOptions{})
}

func (fakeAgent) Configure(context.Context, sandbox.Sandbox, Config) error { return nil }

func (fakeAgent) Launch(_ context.Context, target sandbox.Sandbox, options LaunchOptions) error {
	command := append([]string{"fake-agent"}, options.Args...)
	return target.Exec(context.Background(), command, sandbox.ExecOptions{
		WorkingDir: options.WorkingDir,
		TTY:        options.TTY,
	})
}

func (fakeAgent) Version(context.Context, sandbox.Sandbox) (string, error) {
	return "v-test", nil
}

var _ Agent = fakeAgent{}

func TestCapabilities(t *testing.T) {
	capabilities := fakeAgent{}.Capabilities()
	if !capabilities.SupportsProvider("fake-provider") {
		t.Fatal("expected fake-provider support")
	}
	if !capabilities.SupportsImage("image:tag") {
		t.Fatal("expected image support")
	}
	if capabilities.SupportsProvider("other-provider") {
		t.Fatal("unexpected provider support")
	}
}

func TestAgentUsesSandboxHandleWithoutProviderDetails(t *testing.T) {
	target := &fakeSandbox{}
	a := fakeAgent{}

	if err := a.Install(context.Background(), target); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := a.Launch(context.Background(), target, LaunchOptions{
		WorkingDir: "/workspace",
		Args:       []string{"run", "--flag"},
		TTY:        true,
	}); err != nil {
		t.Fatalf("launch: %v", err)
	}

	if len(target.commands) != 2 {
		t.Fatalf("commands = %v, want install and launch", target.commands)
	}
	if got := target.commands[1][0]; got != "fake-agent" {
		t.Fatalf("launch command = %q, want fake-agent", got)
	}
}
