package cmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/agent"
	"opodmancode/internal/environment"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
)

type envFakeAgent struct {
	launches []agent.LaunchOptions
	env      []string
}

func (f *envFakeAgent) Environment() []string {
	return append([]string(nil), f.env...)
}

func (*envFakeAgent) Name() string { return "opencode" }

func (*envFakeAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman"}, Images: image.Supported()}
}

func (*envFakeAgent) CheckAvailability(context.Context) error { return nil }

func (*envFakeAgent) AuthInstructions() []string {
	return []string{
		"fake auth instructions",
		"fake-agent auth login",
	}
}
func (*envFakeAgent) Install(context.Context, sandbox.Sandbox) error                 { return nil }
func (*envFakeAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error { return nil }
func (f *envFakeAgent) Launch(_ context.Context, _ sandbox.Sandbox, options agent.LaunchOptions) error {
	f.launches = append(f.launches, options)
	return nil
}
func (*envFakeAgent) Version(context.Context, sandbox.Sandbox) (string, error) { return "v-test", nil }

type envFakeSandbox struct {
	id           string
	status       sandbox.Status
	execErr      error
	commands     [][]string
	execOptions  []sandbox.ExecOptions
	shellOptions []sandbox.ShellOptions
}

func (f *envFakeSandbox) ID() string { return f.id }

func (f *envFakeSandbox) Inspect(context.Context) (sandbox.Info, error) {
	return sandbox.Info{ID: f.id, Status: f.status}, nil
}
func (f *envFakeSandbox) Start(context.Context) error {
	f.status = sandbox.StatusRunning
	return nil
}
func (f *envFakeSandbox) Stop(context.Context) error {
	f.status = sandbox.StatusStopped
	return nil
}
func (f *envFakeSandbox) Restart(context.Context) error {
	f.status = sandbox.StatusRunning
	return nil
}
func (f *envFakeSandbox) Exec(_ context.Context, command []string, options sandbox.ExecOptions) error {
	f.commands = append(f.commands, command)
	f.execOptions = append(f.execOptions, options)
	return f.execErr
}

func (f *envFakeSandbox) Shell(_ context.Context, options sandbox.ShellOptions) error {
	f.shellOptions = append(f.shellOptions, options)
	return f.execErr
}

type envFakeProvider struct {
	sandboxes map[string]*envFakeSandbox
	execErr   error
	removes   []string
}

func (p *envFakeProvider) Name() string { return "podman" }

func (p *envFakeProvider) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{Agents: []string{"opencode"}, Images: image.Supported()}
}
func (p *envFakeProvider) CheckAvailability(context.Context) error { return nil }
func (p *envFakeProvider) Create(_ context.Context, config sandbox.Config) (sandbox.Sandbox, error) {
	target := &envFakeSandbox{id: config.Name, status: sandbox.StatusStopped, execErr: p.execErr}
	p.sandboxes[config.Name] = target
	return target, nil
}
func (p *envFakeProvider) Attach(_ context.Context, id string) (sandbox.Sandbox, error) {
	target, ok := p.sandboxes[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", sandbox.ErrNotFound, id)
	}
	return target, nil
}
func (p *envFakeProvider) Remove(_ context.Context, id string) error {
	if _, ok := p.sandboxes[id]; !ok {
		return fmt.Errorf("%w: %s", sandbox.ErrNotFound, id)
	}
	delete(p.sandboxes, id)
	p.removes = append(p.removes, id)
	return nil
}

func (p *envFakeProvider) EnsureVolume(context.Context, string, map[string]string) error {
	return nil
}

func (p *envFakeProvider) RemoveVolume(context.Context, string) error { return nil }

func envTestFactories(t *testing.T) (envFactories, *envFakeProvider) {
	factories, provider, _ := envTestFactoriesWithAgent(t)
	return factories, provider
}

func envTestFactoriesWithAgent(t *testing.T) (envFactories, *envFakeProvider, *envFakeAgent) {
	t.Helper()

	agentInstance := &envFakeAgent{}
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", agentInstance); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	provider := &envFakeProvider{sandboxes: make(map[string]*envFakeSandbox)}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", provider); err != nil {
		t.Fatalf("register provider: %v", err)
	}

	dir := filepath.Join(t.TempDir(), "environments")
	configPath := filepath.Join(filepath.Dir(dir), "config.json")
	factories := envFactories{
		configPath: func() (string, error) { return configPath, nil },
		manager: func() (*environment.Manager, error) {
			return &environment.Manager{
				Store:     environment.Store{Dir: dir},
				Agents:    agents,
				Providers: providers,
			}, nil
		},
	}
	return factories, provider, agentInstance
}

func executeEnv(t *testing.T, factories envFactories, args ...string) (string, error) {
	t.Helper()

	root := newRootCmd("v-test", newAppFactories())
	addEnvCommands(root, factories)
	addVolumeCommands(root, factories)
	addPortCommands(root, factories)
	var out bytes.Buffer
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&out)
	err := root.Execute()
	return out.String(), err
}

func executeExecution(t *testing.T, factories envFactories, input io.Reader, args ...string) (string, error) {
	t.Helper()

	root := newRootCmd("v-test", newAppFactories())
	addEnvCommands(root, factories)
	addVolumeCommands(root, factories)
	addPortCommands(root, factories)
	addExecutionCommands(root, factories)
	addLaunchCommand(root, factories)
	addAuthCommand(root, factories)
	var out bytes.Buffer
	root.SetArgs(args)
	root.SetIn(input)
	root.SetOut(&out)
	root.SetErr(&out)
	err := root.Execute()
	return out.String(), err
}

func TestEnvLifecycleCommands(t *testing.T) {
	factories, provider := envTestFactories(t)

	out, err := executeEnv(t, factories, "env", "create", "development", "--image", "alpine:3.20")
	if err != nil {
		t.Fatalf("create: %v\n%s", err, out)
	}
	if !strings.Contains(out, "created development") || !strings.Contains(out, image.Alpine) {
		t.Fatalf("create output = %q", out)
	}

	out, err = executeEnv(t, factories, "env", "ls")
	if err != nil {
		t.Fatalf("ls: %v\n%s", err, out)
	}
	for _, want := range []string{"NAME", "development", "opencode", "podman", image.Alpine, "stopped"} {
		if !strings.Contains(out, want) {
			t.Fatalf("ls output does not contain %q: %s", want, out)
		}
	}

	for _, command := range []string{"start", "stop", "restart"} {
		out, err = executeEnv(t, factories, "env", command, "development")
		if err != nil {
			t.Fatalf("%s: %v\n%s", command, err, out)
		}
	}
	target := provider.sandboxes[environment.ContainerName("development")]
	if target == nil || target.status != sandbox.StatusRunning {
		t.Fatalf("sandbox after lifecycle commands = %+v", target)
	}

	out, err = executeEnv(t, factories, "env", "inspect", "development")
	if err != nil {
		t.Fatalf("inspect: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"name": "development"`) || !strings.Contains(out, "sandbox_status: running") {
		t.Fatalf("inspect output = %s", out)
	}
}

func TestEnvRecreateRequiresConsentAndAppliesImageChange(t *testing.T) {
	factories, provider := envTestFactories(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}

	out, err := executeEnv(t, factories, "env", "recreate", "development", "--image", "alpine:3.20")
	if err != nil {
		t.Fatalf("recreate plan: %v\n%s", err, out)
	}
	for _, want := range []string{"/state", "preserved", "lost", "--yes", "alpine:3.20"} {
		if !strings.Contains(out, want) {
			t.Fatalf("plan output %q does not contain %q", out, want)
		}
	}
	if len(provider.removes) != 0 {
		t.Fatal("sandbox was removed without consent")
	}

	out, err = executeEnv(t, factories, "env", "recreate", "development", "--image", "alpine:3.20", "--yes")
	if err != nil {
		t.Fatalf("recreate: %v\n%s", err, out)
	}
	if !strings.Contains(out, "recreated development") || len(provider.removes) != 1 {
		t.Fatalf("recreate output = %q, removals = %v", out, provider.removes)
	}
	out, err = executeEnv(t, factories, "env", "inspect", "development")
	if err != nil || !strings.Contains(out, "alpine:3.20") {
		t.Fatalf("inspect after recreate = %q, %v", out, err)
	}
}

func TestEnvRemoveRequiresConsent(t *testing.T) {
	factories, provider := envTestFactories(t)

	if _, err := executeEnv(t, factories, "env", "create", "work"); err != nil {
		t.Fatalf("create: %v", err)
	}

	out, err := executeEnv(t, factories, "env", "rm", "work")
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("rm without force error = %v, want consent guidance", err)
	}
	if len(provider.sandboxes) != 1 {
		t.Fatal("sandbox was removed without consent")
	}

	out, err = executeEnv(t, factories, "env", "rm", "work", "--force")
	if err != nil {
		t.Fatalf("rm --force: %v\n%s", err, out)
	}
	if len(provider.sandboxes) != 0 {
		t.Fatal("sandbox was not removed")
	}
	if !strings.Contains(out, "removed work") {
		t.Fatalf("rm output = %q", out)
	}
}

func TestEnvCreateRejectsUnsupportedOptions(t *testing.T) {
	factories, _ := envTestFactories(t)

	tests := [][]string{
		{"env", "create", "bad-image", "--image", "ubuntu:24.04"},
		{"env", "create", "bad-agent", "--agent", "claude"},
		{"env", "create", "bad-provider", "--provider", "docker"},
	}
	for _, args := range tests {
		if _, err := executeEnv(t, factories, args...); err == nil {
			t.Fatalf("%v: expected explicit error", args)
		}
	}
}
