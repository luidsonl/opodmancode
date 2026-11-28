package sandbox

import (
	"context"
	"testing"
)

type fakeSandbox struct {
	id       string
	commands [][]string
}

func (f *fakeSandbox) ID() string { return f.id }

func (f *fakeSandbox) Inspect(context.Context) (Info, error) {
	return Info{ID: f.id, Status: StatusRunning}, nil
}

func (f *fakeSandbox) Start(context.Context) error   { return nil }
func (f *fakeSandbox) Stop(context.Context) error    { return nil }
func (f *fakeSandbox) Restart(context.Context) error { return nil }

func (f *fakeSandbox) Exec(_ context.Context, command []string, _ ExecOptions) error {
	f.commands = append(f.commands, command)
	return nil
}

func (f *fakeSandbox) Shell(context.Context, ShellOptions) error { return nil }

type fakeProvider struct{}

func (fakeProvider) Name() string { return "fake-provider" }

func (fakeProvider) Capabilities() Capabilities {
	return Capabilities{Agents: []string{"fake-agent"}, Images: []string{"image:tag"}}
}

func (fakeProvider) CheckAvailability(context.Context) error { return nil }

func (fakeProvider) Create(_ context.Context, config Config) (Sandbox, error) {
	return &fakeSandbox{id: config.Name}, nil
}

func (fakeProvider) Attach(_ context.Context, id string) (Sandbox, error) {
	return &fakeSandbox{id: id}, nil
}

func (fakeProvider) Remove(context.Context, string) error { return nil }

func (fakeProvider) EnsureVolume(context.Context, string, map[string]string) error { return nil }

func (fakeProvider) RemoveVolume(context.Context, string) error { return nil }

var (
	_ Sandbox         = (*fakeSandbox)(nil)
	_ SandboxProvider = fakeProvider{}
)

func TestCapabilities(t *testing.T) {
	capabilities := fakeProvider{}.Capabilities()
	if !capabilities.SupportsAgent("fake-agent") {
		t.Fatal("expected fake-agent support")
	}
	if !capabilities.SupportsImage("image:tag") {
		t.Fatal("expected image support")
	}
	if capabilities.SupportsAgent("other-agent") {
		t.Fatal("unexpected agent support")
	}
}

func TestProviderCanCreateSandboxHandle(t *testing.T) {
	target, err := fakeProvider{}.Create(context.Background(), Config{Name: "environment-1"})
	if err != nil {
		t.Fatalf("create sandbox: %v", err)
	}
	if target.ID() != "environment-1" {
		t.Fatalf("sandbox id = %q", target.ID())
	}
}
