package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"opodmancode/internal/agent"
	imagepkg "opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

type fakeSandbox struct {
	labels    map[string]string
	commands  [][]string
	options   []sandbox.ExecOptions
	versionOK bool
	execErr   error
}

func (f *fakeSandbox) ID() string { return "sandbox-1" }

func (f *fakeSandbox) Inspect(context.Context) (sandbox.Info, error) {
	return sandbox.Info{ID: f.ID(), Labels: f.labels, Status: sandbox.StatusRunning}, nil
}

func (f *fakeSandbox) Start(context.Context) error   { return nil }
func (f *fakeSandbox) Stop(context.Context) error    { return nil }
func (f *fakeSandbox) Restart(context.Context) error { return nil }

func (f *fakeSandbox) Exec(_ context.Context, command []string, options sandbox.ExecOptions) error {
	f.commands = append(f.commands, append([]string(nil), command...))
	f.options = append(f.options, options)
	if f.execErr != nil {
		return f.execErr
	}
	if len(command) == 2 && command[0] == binaryPath && command[1] == "--version" {
		if !f.versionOK {
			return errors.New("opencode: not found")
		}
		if options.Stdout != nil {
			_, _ = options.Stdout.Write([]byte("opencode 2.4.2\n"))
		}
		return nil
	}
	if len(command) == 3 && command[0] == "bash" && command[1] == installerPath && command[2] == "--no-modify-path" {
		f.versionOK = true
	}
	return nil
}

func (f *fakeSandbox) Shell(context.Context, sandbox.ShellOptions) error { return nil }

func sandboxWithImage(name string) *fakeSandbox {
	return &fakeSandbox{labels: map[string]string{"image": name}}
}

func TestAdapterDeclaresOnlySupportedCombinations(t *testing.T) {
	a := New()
	if got := a.Name(); got != "opencode" {
		t.Fatalf("name = %q, want opencode", got)
	}

	capabilities := a.Capabilities()
	if len(capabilities.Providers) != 1 || capabilities.Providers[0] != "podman" {
		t.Fatalf("providers = %v, want podman only", capabilities.Providers)
	}
	for _, name := range imagepkg.Supported() {
		if !capabilities.SupportsImage(name) {
			t.Fatalf("missing image support: %s", name)
		}
	}
	if err := a.CheckAvailability(context.Background()); err != nil {
		t.Fatalf("host availability check must be a no-op: %v", err)
	}
}

func TestInstallUsesDebianStepsInsideSandbox(t *testing.T) {
	target := sandboxWithImage(imagepkg.Debian)

	if err := New().Install(context.Background(), target); err != nil {
		t.Fatalf("install: %v", err)
	}

	joined := make([]string, 0, len(target.commands))
	for _, command := range target.commands {
		joined = append(joined, strings.Join(command, " "))
	}
	want := []string{
		"/root/.opencode/bin/opencode --version",
		"apt-get update",
		"apt-get install -y --no-install-recommends ca-certificates curl bash",
		"curl -fsSL https://opencode.ai/v2/install -o /tmp/opencode-install.sh",
		"bash /tmp/opencode-install.sh --no-modify-path",
		"/root/.opencode/bin/opencode --version",
	}
	if len(joined) != len(want) {
		t.Fatalf("commands = %v, want %v", joined, want)
	}
	for i := range want {
		if joined[i] != want[i] {
			t.Fatalf("command %d = %q, want %q", i, joined[i], want[i])
		}
	}
}

func TestInstallUsesAlpineStepsInsideSandbox(t *testing.T) {
	target := sandboxWithImage(imagepkg.Alpine)

	if err := New().Install(context.Background(), target); err != nil {
		t.Fatalf("install: %v", err)
	}

	foundApk := false
	for _, command := range target.commands {
		if strings.Join(command, " ") == "apk add --no-cache ca-certificates curl bash" {
			foundApk = true
		}
	}
	if !foundApk {
		t.Fatalf("commands = %v, want apk install", target.commands)
	}
}

func TestInstallSkipsWhenAlreadyInstalled(t *testing.T) {
	target := sandboxWithImage(imagepkg.Debian)
	target.versionOK = true

	if err := New().Install(context.Background(), target); err != nil {
		t.Fatalf("install: %v", err)
	}
	if len(target.commands) != 1 {
		t.Fatalf("commands = %v, want one version check", target.commands)
	}
}

func TestInstallRejectsMissingOrUnsupportedImage(t *testing.T) {
	if err := New().Install(context.Background(), &fakeSandbox{}); err == nil {
		t.Fatal("expected missing-image error")
	}
	if err := New().Install(context.Background(), sandboxWithImage("ubuntu:24.04")); err == nil {
		t.Fatal("expected unsupported-image error")
	}
}

func TestConfigureAndVersion(t *testing.T) {
	target := sandboxWithImage(imagepkg.Debian)

	if err := New().Configure(context.Background(), target, agent.Config{Version: "latest"}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if got := strings.Join(target.commands[0], " "); got != "mkdir -p /root/.config/opencode" {
		t.Fatalf("configure command = %q", got)
	}

	if err := New().Configure(context.Background(), target, agent.Config{
		Settings: map[string]json.RawMessage{"key": json.RawMessage(`"value"`)},
	}); err == nil {
		t.Fatal("expected unsupported-settings error")
	}

	target.versionOK = true
	version, err := New().Version(context.Background(), target)
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if version != "opencode 2.4.2" {
		t.Fatalf("version = %q", version)
	}
}

func TestAuthInstructionsStayInsideSandbox(t *testing.T) {
	lines := New().AuthInstructions()
	joined := strings.Join(lines, "\n")
	for _, want := range []string{binaryPath + " auth login", "credentials stay inside this sandbox"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("instructions %q do not contain %q", joined, want)
		}
	}
	for _, forbidden := range []string{"/home/", ".ssh", "ANTHROPIC_API_KEY", "OPENAI_API_KEY"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("instructions contain host credential reference %q: %s", forbidden, joined)
		}
	}
}

func TestLaunchForwardsArgvAndStdio(t *testing.T) {
	target := sandboxWithImage(imagepkg.Debian)
	stdin := strings.NewReader("input")
	var stdout, stderr bytes.Buffer

	err := New().Launch(context.Background(), target, agent.LaunchOptions{
		WorkingDir: "/workspace/api",
		Args:       []string{"run", "--model", "example"},
		TTY:        true,
		Stdin:      stdin,
		Stdout:     &stdout,
		Stderr:     &stderr,
	})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}

	if got := strings.Join(target.commands[0], " "); got != binaryPath+" run --model example" {
		t.Fatalf("launch command = %q", got)
	}
	options := target.options[0]
	if options.WorkingDir != "/workspace/api" || !options.TTY {
		t.Fatalf("launch options = %+v", options)
	}
	if options.Stdin != stdin || options.Stdout != &stdout || options.Stderr != &stderr {
		t.Fatalf("launch stdio = %+v", options)
	}
}

var _ sandbox.Sandbox = (*fakeSandbox)(nil)
