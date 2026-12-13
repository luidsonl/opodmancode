package claudecode

import (
	"context"
	"io"
	"testing"

	"opodmancode/internal/agent"
	imagepkg "opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

type fakeSandbox struct {
	info sandbox.Info
	exec []struct {
		command []string
		options sandbox.ExecOptions
	}
}

func (f *fakeSandbox) ID() string { return f.info.ID }
func (f *fakeSandbox) Inspect(context.Context) (sandbox.Info, error) { return f.info, nil }
func (f *fakeSandbox) Start(context.Context) error { return nil }
func (f *fakeSandbox) Stop(context.Context) error { return nil }
func (f *fakeSandbox) Restart(context.Context) error { return nil }
func (f *fakeSandbox) Exec(_ context.Context, command []string, options sandbox.ExecOptions) error {
	f.exec = append(f.exec, struct {
		command []string
		options sandbox.ExecOptions
	}{command: append([]string(nil), command...), options: options})
	if options.Stdout != nil {
		_, _ = io.WriteString(options.Stdout, "claude 1.0.0\n")
	}
	return nil
}
func (f *fakeSandbox) Shell(context.Context, sandbox.ShellOptions) error { return nil }

func TestCapabilitiesDeclareBothSupportedProviders(t *testing.T) {
	caps := New().Capabilities()
	wantProviders := []string{"podman", "docker"}
	if len(caps.Providers) != len(wantProviders) {
		t.Fatalf("providers = %v", caps.Providers)
	}
	for i, want := range wantProviders {
		if caps.Providers[i] != want {
			t.Fatalf("providers[%d] = %q, want %q", i, caps.Providers[i], want)
		}
	}
	if len(caps.Images) != len(imagepkg.Supported()) {
		t.Fatalf("images = %v, want %v", caps.Images, imagepkg.Supported())
	}
}

func TestEnvironmentUsesContainerLocalPaths(t *testing.T) {
	env := New().Environment()
	want := []string{
		"HOME=/root",
		"XDG_CONFIG_HOME=/root/.config",
		"XDG_CACHE_HOME=/root/.cache",
		"XDG_DATA_HOME=/root/.local/share",
	}
	for i, value := range want {
		if env[i] != value {
			t.Fatalf("env[%d] = %q, want %q", i, env[i], value)
		}
	}
}

func TestLaunchUsesSuppliedWorkDirAndArgv(t *testing.T) {
	sb := &fakeSandbox{info: sandbox.Info{ID: "1", Name: "n", Status: sandbox.StatusRunning, Labels: map[string]string{"image": imagepkg.Debian}}}
	err := New().Launch(context.Background(), sb, agent.LaunchOptions{WorkingDir: "/workspace/api", Args: []string{"--help"}})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if len(sb.exec) != 1 {
		t.Fatalf("exec calls = %d", len(sb.exec))
	}
	call := sb.exec[0]
	if call.command[0] != "claude" || call.command[1] != "--help" {
		t.Fatalf("command = %v", call.command)
	}
	if call.options.WorkingDir != "/workspace/api" {
		t.Fatalf("workdir = %q", call.options.WorkingDir)
	}
}
