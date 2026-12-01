package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"opodmancode/internal/agent"
	"opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

type execCall struct {
	command []string
	options sandbox.ExecOptions
}

type fakeSandbox struct {
	imageName   string
	calls       []execCall
	versionCall int
}

func (f *fakeSandbox) ID() string { return "container-id" }
func (f *fakeSandbox) Inspect(context.Context) (sandbox.Info, error) {
	return sandbox.Info{Labels: map[string]string{"image": f.imageName}}, nil
}
func (f *fakeSandbox) Start(context.Context) error   { return nil }
func (f *fakeSandbox) Stop(context.Context) error    { return nil }
func (f *fakeSandbox) Restart(context.Context) error { return nil }
func (f *fakeSandbox) Shell(context.Context, sandbox.ShellOptions) error {
	return nil
}
func (f *fakeSandbox) Exec(_ context.Context, command []string, options sandbox.ExecOptions) error {
	f.calls = append(f.calls, execCall{command: append([]string(nil), command...), options: options})
	if len(command) > 1 && strings.HasSuffix(command[0], "/opencode") && command[1] == "--version" {
		f.versionCall++
		if f.versionCall == 1 {
			return errors.New("binary is absent")
		}
		if options.Stdout != nil {
			_, _ = options.Stdout.Write([]byte("v-test\n"))
		}
	}
	return nil
}

func (f *fakeSandbox) joinedCommands() []string {
	out := make([]string, 0, len(f.calls))
	for _, call := range f.calls {
		out = append(out, strings.Join(call.command, " "))
	}
	return out
}

func TestEnvironmentUsesContainerLocalPathsWithoutStateVolume(t *testing.T) {
	values := New().Environment()
	joined := strings.Join(values, " ")
	for _, want := range []string{
		"HOME=/root", "XDG_CONFIG_HOME=/root/.config", "XDG_CACHE_HOME=/root/.cache",
		"XDG_DATA_HOME=/root/.local/share", "PATH=/root/.opencode/bin:",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("environment %q does not contain %q", joined, want)
		}
	}
	if strings.Contains(joined, "/state") {
		t.Fatalf("environment still references /state: %q", joined)
	}
}

func TestLaunchUsesSuppliedWorkDirAndArgv(t *testing.T) {
	target := &fakeSandbox{imageName: image.Debian}
	adapter := New()
	err := adapter.Launch(context.Background(), target, agent.LaunchOptions{
		WorkingDir: "/workspace/services/api",
		Args:       []string{"--print", "hi"},
		TTY:        true,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if len(target.calls) != 1 {
		t.Fatalf("exec calls = %d, want 1", len(target.calls))
	}
	call := target.calls[0]
	if got := strings.Join(call.command, " "); got != binaryPath+" --print hi" {
		t.Fatalf("command = %q", got)
	}
	if call.options.WorkingDir != "/workspace/services/api" || !call.options.TTY {
		t.Fatalf("options = %+v", call.options)
	}
}

func TestLaunchWithoutWorkDirDoesNotHardcodeWorkspace(t *testing.T) {
	target := &fakeSandbox{imageName: image.Debian}
	if err := New().Launch(context.Background(), target, agent.LaunchOptions{}); err != nil {
		t.Fatalf("launch: %v", err)
	}
	if target.calls[0].options.WorkingDir != "" {
		t.Fatalf("workdir = %q, want empty", target.calls[0].options.WorkingDir)
	}
}

func TestConfigureRejectsSettings(t *testing.T) {
	target := &fakeSandbox{imageName: image.Debian}
	settings := map[string]json.RawMessage{"key": json.RawMessage(`1`)}
	if err := New().Configure(context.Background(), target, agent.Config{Settings: settings}); err == nil {
		t.Fatal("unsupported settings were accepted")
	}
}

func TestInstallUsesDistroSpecificStepsInsideSandbox(t *testing.T) {
	tests := []struct {
		image string
		want  string
	}{
		{image: image.Debian, want: "apt-get install -y --no-install-recommends ca-certificates curl bash"},
		{image: image.Alpine, want: "apk add --no-cache ca-certificates curl bash"},
	}
	for _, tt := range tests {
		t.Run(tt.image, func(t *testing.T) {
			target := &fakeSandbox{imageName: tt.image}
			if err := New().Install(context.Background(), target); err != nil {
				t.Fatalf("install: %v", err)
			}
			commands := target.joinedCommands()
			found := false
			for _, command := range commands {
				if command == tt.want {
					found = true
				}
				if strings.Contains(command, "/state") {
					t.Fatalf("install command references /state: %q", command)
				}
			}
			if !found {
				t.Fatalf("commands %q do not contain %q", commands, tt.want)
			}
			for _, call := range target.calls {
				if strings.Contains(strings.Join(call.options.Env, " "), "/state") {
					t.Fatalf("exec env references /state: %v", call.options.Env)
				}
			}
		})
	}
}

func TestCapabilitiesDeclareBothSupportedProviders(t *testing.T) {
	got := New().Capabilities()
	for _, want := range []string{"podman", "docker"} {
		if !got.SupportsProvider(want) {
			t.Fatalf("providers = %v, do not include %q", got.Providers, want)
		}
	}
	if len(got.Providers) != 2 {
		t.Fatalf("providers = %v, want only podman and docker", got.Providers)
	}
}

type gitFakeSandbox struct {
	fakeSandbox
	gitInstalled bool
}

func (f *gitFakeSandbox) Exec(ctx context.Context, command []string, options sandbox.ExecOptions) error {
	f.calls = append(f.calls, execCall{command: append([]string(nil), command...), options: options})
	if len(command) == 2 && command[0] == "git" && command[1] == "--version" {
		if !f.gitInstalled {
			return errors.New("git missing")
		}
		if options.Stdout != nil {
			_, _ = options.Stdout.Write([]byte("git version 2.39.2\n"))
		}
		return nil
	}
	if len(command) >= 3 && command[0] == "apk" && command[1] == "add" {
		f.gitInstalled = true
	}
	if len(command) >= 4 && command[0] == "apt-get" && command[1] == "install" {
		for _, arg := range command {
			if arg == "git" {
				f.gitInstalled = true
			}
		}
	}
	return nil
}

func TestConfigureInstallsAndConfiguresGit(t *testing.T) {
	tests := []struct {
		image       string
		wantInstall string
	}{
		{image: image.Debian, wantInstall: "apt-get install -y --no-install-recommends git"},
		{image: image.Alpine, wantInstall: "apk add --no-cache git"},
	}
	for _, tt := range tests {
		t.Run(tt.image, func(t *testing.T) {
			target := &gitFakeSandbox{fakeSandbox: fakeSandbox{imageName: tt.image}}
			err := New().Configure(context.Background(), target, agent.Config{
				Settings: map[string]json.RawMessage{
					"git.user.name":  json.RawMessage(`"Luidson Lima"`),
					"git.user.email": json.RawMessage(`"luidson@example.com"`),
				},
			})
			if err != nil {
				t.Fatalf("configure: %v", err)
			}
			commands := target.joinedCommands()
			foundInstall := false
			foundName := false
			foundEmail := false
			for _, command := range commands {
				if command == tt.wantInstall {
					foundInstall = true
				}
				if command == "git config --global user.name Luidson Lima" {
					foundName = true
				}
				if command == "git config --global user.email luidson@example.com" {
					foundEmail = true
				}
			}
			if !foundInstall || !foundName || !foundEmail {
				t.Fatalf("commands missing git setup: %q", commands)
			}
		})
	}
}
