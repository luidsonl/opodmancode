package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"opodmancode/internal/agent"
	"opodmancode/internal/config"
	"opodmancode/internal/environment"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
)

type cmdFakeSandbox struct {
	id       string
	config   sandbox.Config
	status   sandbox.Status
	shells   []sandbox.ShellOptions
	starts   int
	stops    int
	restarts int
}

func (f *cmdFakeSandbox) ID() string { return f.id }
func (f *cmdFakeSandbox) Inspect(context.Context) (sandbox.Info, error) {
	return sandbox.Info{ID: f.id, Name: f.config.Name, Status: f.status, Labels: f.config.Labels}, nil
}
func (f *cmdFakeSandbox) Start(context.Context) error {
	f.starts++
	f.status = sandbox.StatusRunning
	return nil
}
func (f *cmdFakeSandbox) Stop(context.Context) error {
	f.stops++
	f.status = sandbox.StatusStopped
	return nil
}
func (f *cmdFakeSandbox) Restart(context.Context) error {
	f.restarts++
	return nil
}
func (f *cmdFakeSandbox) Exec(context.Context, []string, sandbox.ExecOptions) error {
	return nil
}
func (f *cmdFakeSandbox) Shell(_ context.Context, options sandbox.ShellOptions) error {
	f.shells = append(f.shells, options)
	return nil
}

type cmdFakeProvider struct {
	sandboxes map[string]*cmdFakeSandbox
	creates   int
}

func (p *cmdFakeProvider) Name() string { return "podman" }
func (p *cmdFakeProvider) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{Agents: []string{"opencode"}, Images: image.Supported()}
}
func (p *cmdFakeProvider) CheckAvailability(context.Context) error { return nil }
func (p *cmdFakeProvider) Create(_ context.Context, cfg sandbox.Config) (sandbox.Sandbox, error) {
	if p.sandboxes == nil {
		p.sandboxes = make(map[string]*cmdFakeSandbox)
	}
	if _, exists := p.sandboxes[cfg.Name]; exists {
		return nil, errors.New("container already exists")
	}
	target := &cmdFakeSandbox{id: cfg.Name, config: cfg, status: sandbox.StatusStopped}
	p.sandboxes[cfg.Name] = target
	p.creates++
	return target, nil
}
func (p *cmdFakeProvider) Attach(_ context.Context, id string, _ map[string]string) (sandbox.Sandbox, error) {
	target, ok := p.sandboxes[id]
	if !ok {
		return nil, sandbox.ErrNotFound
	}
	return target, nil
}
func (p *cmdFakeProvider) Remove(_ context.Context, id string, _ map[string]string) error {
	delete(p.sandboxes, id)
	return nil
}

type cmdFakeAgent struct {
	launches []agent.LaunchOptions
}

func (*cmdFakeAgent) Environment() []string { return []string{"HOME=/root"} }
func (*cmdFakeAgent) Name() string          { return "opencode" }
func (*cmdFakeAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman"}, Images: image.Supported()}
}
func (*cmdFakeAgent) CheckAvailability(context.Context) error { return nil }
func (*cmdFakeAgent) Install(context.Context, sandbox.Sandbox) error {
	return nil
}
func (*cmdFakeAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error {
	return nil
}
func (f *cmdFakeAgent) Launch(_ context.Context, _ sandbox.Sandbox, options agent.LaunchOptions) error {
	f.launches = append(f.launches, options)
	return nil
}
func (*cmdFakeAgent) Version(context.Context, sandbox.Sandbox) (string, error) {
	return "v-test", nil
}

type cmdTestDeps struct {
	factories  envFactories
	manager    *environment.Manager
	provider   *cmdFakeProvider
	agent      *cmdFakeAgent
	configPath string
}

func newCmdTestDeps(t *testing.T) *cmdTestDeps {
	t.Helper()
	rootDir := t.TempDir()
	configPath := filepath.Join(rootDir, "config", "config.json")
	provider := &cmdFakeProvider{}
	agentInstance := &cmdFakeAgent{}
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", agentInstance); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", provider); err != nil {
		t.Fatalf("register provider: %v", err)
	}
	manager := &environment.Manager{
		Store:     environment.Store{Dir: filepath.Join(rootDir, "config", "environments")},
		Agents:    agents,
		Providers: providers,
	}
	return &cmdTestDeps{
		factories: envFactories{
			manager:    func() (*environment.Manager, error) { return manager, nil },
			configPath: func() (string, error) { return configPath, nil },
		},
		manager:    manager,
		provider:   provider,
		agent:      agentInstance,
		configPath: configPath,
	}
}

func executeRootCommand(deps *cmdTestDeps, stdin string, args ...string) (string, error) {
	root := buildRootCmd("v-test", deps.factories)
	var out bytes.Buffer
	root.SetArgs(args)
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&out)
	err := root.Execute()
	return out.String(), err
}

func mustExecute(t *testing.T, deps *cmdTestDeps, stdin string, args ...string) string {
	t.Helper()
	out, err := executeRootCommand(deps, stdin, args...)
	if err != nil {
		t.Fatalf("execute %v: %v\n%s", args, err, out)
	}
	return out
}

func makeProject(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(append([]string{t.TempDir()}, parts...)...)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create project %s: %v", dir, err)
	}
	return dir
}

func singleEnvironment(t *testing.T, deps *cmdTestDeps) *environment.Config {
	t.Helper()
	configs, err := deps.manager.Store.List()
	if err != nil {
		t.Fatalf("list environments: %v", err)
	}
	if len(configs) != 1 {
		t.Fatalf("environments = %d, want 1", len(configs))
	}
	return configs[0]
}

func storedGlobalConfig(t *testing.T, deps *cmdTestDeps) *config.Config {
	t.Helper()
	cfg, _, err := loadGlobalConfig(deps.factories)
	if err != nil {
		t.Fatalf("load global config: %v", err)
	}
	return cfg
}

func TestRootHelpAndRemovedCommands(t *testing.T) {
	deps := newCmdTestDeps(t)
	out := mustExecute(t, deps, "")
	if !strings.Contains(out, "Usage:") {
		t.Fatalf("no-arg output = %q, want help", out)
	}

	root := buildRootCmd("v-test", deps.factories)
	registered := make(map[string]bool)
	for _, command := range root.Commands() {
		registered[command.Name()] = true
	}
	for _, removed := range []string{"init", "setup", "auth", "completion", "volumes", "ports"} {
		if registered[removed] {
			t.Fatalf("removed command %q is registered", removed)
		}
	}
	for _, command := range root.Commands() {
		if command.Name() != "env" {
			continue
		}
		for _, sub := range command.Commands() {
			if sub.Name() == "current" || sub.Name() == "recreate" {
				t.Fatalf("removed env subcommand %q is registered", sub.Name())
			}
		}
	}
}

func TestLaunchCreatesNamedEnvironmentAndRecordsPointer(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "myapp")

	mustExecute(t, deps, "", project, "--name", "curious_otter")
	cfg := singleEnvironment(t, deps)
	if cfg.Name != "curious_otter" || cfg.Directory != project {
		t.Fatalf("environment = %+v, want curious_otter at %s", cfg, project)
	}
	if deps.provider.creates != 1 || len(deps.agent.launches) != 1 {
		t.Fatalf("creates = %d, launches = %d", deps.provider.creates, len(deps.agent.launches))
	}
	if got := deps.agent.launches[0].WorkingDir; got != "/workspace" {
		t.Fatalf("workdir = %q, want /workspace", got)
	}
	selected, err := storedGlobalConfig(t, deps).DirectoryEnvironment(project)
	if err != nil || selected != cfg.Name {
		t.Fatalf("pointer = %q, err = %v", selected, err)
	}
}

func TestLaunchCreatesAnimalNameWithoutFlags(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "project")

	mustExecute(t, deps, "", project)
	cfg := singleEnvironment(t, deps)
	if !strings.Contains(cfg.Name, "_") {
		t.Fatalf("generated name = %q, want adjective_animal", cfg.Name)
	}
}

func TestInheritedLaunchMapsDescendantAndRecordsPointer(t *testing.T) {
	deps := newCmdTestDeps(t)
	root := makeProject(t, "repo")
	child := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}

	mustExecute(t, deps, "", "env", "create", root, "--name", "curious_otter")
	global := storedGlobalConfig(t, deps)
	if _, err := global.DirectoryEnvironment(child); err == nil {
		t.Fatal("env create must not implicitly select the environment")
	}

	mustExecute(t, deps, "", child)
	if got := deps.agent.launches[0].WorkingDir; got != "/workspace/services/api" {
		t.Fatalf("inherited workdir = %q, want /workspace/services/api", got)
	}
	selected, err := storedGlobalConfig(t, deps).DirectoryEnvironment(child)
	if err != nil || selected != "curious_otter" {
		t.Fatalf("inherited pointer = %q, err = %v", selected, err)
	}
}

func TestEnvOverrideDoesNotMutatePointerAndAmbiguityRequiresUse(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "project")
	for _, name := range []string{"curious_otter", "brave_panda"} {
		mustExecute(t, deps, "", "env", "create", project, "--name", name)
	}

	mustExecute(t, deps, "", "--env", "brave_panda", project)
	if len(deps.agent.launches) != 1 || deps.agent.launches[0].WorkingDir != "/workspace" {
		t.Fatalf("override launch = %+v", deps.agent.launches)
	}
	global := storedGlobalConfig(t, deps)
	if _, ok := global.DirectoryEnvironments[project]; ok {
		t.Fatal("--env override mutated the stored pointer")
	}

	_, err := executeRootCommand(deps, "", project)
	if err == nil || !strings.Contains(err.Error(), "env use") {
		t.Fatalf("ambiguity error = %v, want env use guidance", err)
	}
	mustExecute(t, deps, "", "env", "use", "brave_panda", project)
	if _, err := storedGlobalConfig(t, deps).DirectoryEnvironment(project); err != nil {
		t.Fatalf("env use did not save pointer: %v", err)
	}
}

func TestEnvUseDoesNotTouchSandboxState(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "project")
	mustExecute(t, deps, "", "env", "create", project, "--name", "curious_otter")
	creates := deps.provider.creates

	mustExecute(t, deps, "", "env", "use", "curious_otter", project)
	if deps.provider.creates != creates {
		t.Fatalf("creates = %d, want %d; env use touched sandbox state", deps.provider.creates, creates)
	}
	for name, sandboxState := range deps.provider.sandboxes {
		if sandboxState.starts != 0 || sandboxState.stops != 0 || sandboxState.restarts != 0 {
			t.Fatalf("env use touched %s: starts=%d stops=%d restarts=%d",
				name, sandboxState.starts, sandboxState.stops, sandboxState.restarts)
		}
	}
}

func TestWhoamiReportsSelectionAndStatus(t *testing.T) {
	deps := newCmdTestDeps(t)
	root := makeProject(t, "repo")
	child := filepath.Join(root, "api")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}
	mustExecute(t, deps, "", "env", "create", root, "--name", "curious_otter")
	mustExecute(t, deps, "", child)

	out := mustExecute(t, deps, "", "whoami", child)
	for _, want := range []string{
		"name: curious_otter", "root directory: " + root, "working directory: /workspace/api",
		"selection:", "sandbox status: running", "provider: podman", "network: default",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("whoami output %q does not contain %q", out, want)
		}
	}
	cfg := singleEnvironment(t, deps)
	if !strings.Contains(out, "id: "+cfg.ID) {
		t.Fatalf("whoami output %q does not contain id %q", out, cfg.ID)
	}
}

func TestConfigUpdatesDefaultsAndWarnsAboutDocker(t *testing.T) {
	deps := newCmdTestDeps(t)
	out := mustExecute(t, deps, "", "config")
	if !strings.Contains(out, "provider: podman") || !strings.Contains(out, "image: debian:12-slim") {
		t.Fatalf("config output = %q", out)
	}

	out = mustExecute(t, deps, "", "config", "provider", "docker")
	if !strings.Contains(out, "no Docker adapter exists in v1") {
		t.Fatalf("docker warning = %q", out)
	}
	mustExecute(t, deps, "", "config", "network", "host")
	cfg := storedGlobalConfig(t, deps)
	if cfg.Defaults.Provider != "docker" || cfg.Defaults.Network != "host" {
		t.Fatalf("defaults = %+v, want docker/host", cfg.Defaults)
	}
}

func TestDockerPreferenceFailsExplicitlyWithoutCreatingContainer(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "project")
	mustExecute(t, deps, "", "config", "provider", "docker")

	_, err := executeRootCommand(deps, "", project)
	if err == nil || !strings.Contains(err.Error(), "docker") {
		t.Fatalf("docker preference error = %v, want explicit unsupported-provider error", err)
	}
	if deps.provider.creates != 0 {
		t.Fatalf("creates = %d, want 0 when Docker is selected", deps.provider.creates)
	}
}

func TestShellUsesSelectedEnvironmentWorkDir(t *testing.T) {
	deps := newCmdTestDeps(t)
	root := makeProject(t, "repo")
	child := filepath.Join(root, "api")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}
	mustExecute(t, deps, "", "env", "create", root, "--name", "curious_otter")
	mustExecute(t, deps, "", "env", "use", "curious_otter", child)

	t.Chdir(child)
	rootCmd := buildRootCmd("v-test", deps.factories)
	var out bytes.Buffer
	rootCmd.SetArgs([]string{"shell"})
	rootCmd.SetIn(strings.NewReader(""))
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("shell: %v\n%s", err, out.String())
	}
	cfg := singleEnvironment(t, deps)
	target := deps.provider.sandboxes[cfg.Sandbox.ContainerName]
	if target == nil || len(target.shells) != 1 || target.shells[0].WorkingDir != "/workspace/api" {
		t.Fatalf("shell options = %+v", target)
	}
}

func TestEnvListForDirectoryIncludesCoveringEnvironments(t *testing.T) {
	deps := newCmdTestDeps(t)
	root := makeProject(t, "repo")
	child := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}
	mustExecute(t, deps, "", "env", "create", root, "--name", "curious_otter")
	mustExecute(t, deps, "", "env", "create", child, "--name", "brave_panda")

	mustExecute(t, deps, "", "env", "use", "brave_panda", child)
	out := mustExecute(t, deps, "", "env", "ls", child)
	if !strings.Contains(out, "curious_otter") || !strings.Contains(out, "brave_panda") || strings.Contains(out, "swift_fox") {
		t.Fatalf("env ls output = %q", out)
	}
	if !strings.Contains(out, "IN USE") {
		t.Fatalf("env ls output has no in-use indicator: %q", out)
	}
	currentRows := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "curious_otter") && strings.Contains(line, "current") {
			t.Fatalf("parent environment was marked current: %q", line)
		}
		if strings.Contains(line, "brave_panda") && strings.Contains(line, "current") {
			currentRows++
		}
	}
	if currentRows != 1 {
		t.Fatalf("current indicator count = %d, want 1 in %q", currentRows, out)
	}
}

func TestEnvListAliasAndRemoveAlias(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "repo")
	mustExecute(t, deps, "", "env", "create", project, "--name", "curious_otter")
	mustExecute(t, deps, "", "env", "use", "curious_otter", project)

	t.Chdir(project)
	out := mustExecute(t, deps, "", "env", "list")
	if !strings.Contains(out, "curious_otter") || !strings.Contains(out, "IN USE") {
		t.Fatalf("env list output = %q", out)
	}
	marked := false
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "curious_otter") && strings.Contains(line, "current") {
			marked = true
		}
	}
	if !marked {
		t.Fatalf("env list did not mark the environment used by $PWD: %q", out)
	}

	out = mustExecute(t, deps, "", "env", "remove", "curious_otter", "--force")
	if !strings.Contains(out, "removed curious_otter") {
		t.Fatalf("env remove output = %q", out)
	}
	if len(deps.provider.sandboxes) != 0 {
		t.Fatalf("env remove left %d managed containers", len(deps.provider.sandboxes))
	}
	if _, err := storedGlobalConfig(t, deps).DirectoryEnvironment(project); err == nil {
		t.Fatal("env remove left a pointer to the removed environment")
	}
}

func TestEnvRemoveRequiresTypedYes(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "repo")
	mustExecute(t, deps, "", "env", "create", project, "--name", "curious_otter")

	out, err := executeRootCommand(deps, "no\n", "env", "rm", "curious_otter")
	if err == nil || !strings.Contains(err.Error(), "was not confirmed") {
		t.Fatalf("declined removal error = %v", err)
	}
	if !strings.Contains(out, "Type 'yes' to confirm") {
		t.Fatalf("removal prompt missing from %q", out)
	}
	if _, err := deps.manager.Get("curious_otter"); err != nil {
		t.Fatalf("declined removal deleted config: %v", err)
	}
	if len(deps.provider.sandboxes) != 1 {
		t.Fatalf("declined removal touched sandboxes: %d left", len(deps.provider.sandboxes))
	}

	out, err = executeRootCommand(deps, "", "env", "rm", "curious_otter")
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("empty confirmation error = %v, want --force guidance", err)
	}

	out = mustExecute(t, deps, "yes\n", "env", "rm", "curious_otter")
	if !strings.Contains(out, "removed curious_otter") {
		t.Fatalf("confirmed removal output = %q", out)
	}
	if len(deps.provider.sandboxes) != 0 {
		t.Fatalf("confirmed removal left %d managed containers", len(deps.provider.sandboxes))
	}
}

func countCurrentRows(out, name string) int {
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, name) && strings.Contains(line, "current") {
			count++
		}
	}
	return count
}

func TestEnvListHonorsOverrideWithoutMutatingPointer(t *testing.T) {
	deps := newCmdTestDeps(t)
	root := makeProject(t, "repo")
	child := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}
	mustExecute(t, deps, "", "env", "create", root, "--name", "curious_otter")
	mustExecute(t, deps, "", "env", "create", child, "--name", "brave_panda")
	mustExecute(t, deps, "", "env", "use", "curious_otter", child)

	out := mustExecute(t, deps, "", "--env", "brave_panda", "env", "ls", child)
	if countCurrentRows(out, "curious_otter") != 0 || countCurrentRows(out, "brave_panda") != 1 {
		t.Fatalf("override marker rows in %q", out)
	}
	selected, err := storedGlobalConfig(t, deps).DirectoryEnvironment(child)
	if err != nil || selected != "curious_otter" {
		t.Fatalf("override mutated pointer: %q, %v", selected, err)
	}
}

func TestEnvListReportsStalePointerAfterShowingCandidates(t *testing.T) {
	deps := newCmdTestDeps(t)
	project := makeProject(t, "repo")
	mustExecute(t, deps, "", "env", "create", project, "--name", "curious_otter")

	global := storedGlobalConfig(t, deps)
	if err := global.SetDirectoryEnvironment(project, "missing_env"); err != nil {
		t.Fatalf("set stale pointer: %v", err)
	}
	if err := config.Save(deps.configPath, global); err != nil {
		t.Fatalf("save stale pointer: %v", err)
	}

	out, err := executeRootCommand(deps, "", "env", "ls", project)
	if err == nil || !strings.Contains(err.Error(), "stale directory environment pointer") {
		t.Fatalf("stale pointer error = %v", err)
	}
	if !strings.Contains(out, "curious_otter") {
		t.Fatalf("stale pointer list omitted candidates: %q", out)
	}
}

func interactiveCreationCommand(t *testing.T, input string, flags ...string) (*creationOptions, *cobra.Command, *bytes.Buffer) {
	t.Helper()
	options := &creationOptions{}
	command := &cobra.Command{Use: "test"}
	addCreationFlags(command, options)
	options.isTerminal = func(io.Reader) bool { return true }
	if err := command.ParseFlags(flags); err != nil {
		t.Fatalf("parse flags %v: %v", flags, err)
	}
	return options, command, bytes.NewBufferString(input)
}

func TestCreationPromptsAgentImageAndNetworkOnly(t *testing.T) {
	options, command, input := interactiveCreationCommand(t, "\nalpine:3.20\nhost\n")
	var out bytes.Buffer
	resolved, err := options.resolve(command, config.New().Defaults, input, &out)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Image != image.Alpine || resolved.Network != "host" || resolved.Agent != "opencode" {
		t.Fatalf("resolved = %+v", resolved)
	}
	for _, want := range []string{"Agent (opencode)", "Image (", "Network (default, host)"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("prompt output %q does not contain %q", out.String(), want)
		}
	}
	if strings.Contains(out.String(), "Provider") {
		t.Fatalf("provider should not be prompted: %q", out.String())
	}
}

func TestCreationFlagsSkipPrompts(t *testing.T) {
	options, command, input := interactiveCreationCommand(t, "",
		"--agent", "opencode", "--image", "alpine:3.20", "--network", "host")
	var out bytes.Buffer
	resolved, err := options.resolve(command, config.New().Defaults, input, &out)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Image != image.Alpine || resolved.Network != "host" {
		t.Fatalf("resolved = %+v", resolved)
	}
	if out.Len() != 0 {
		t.Fatalf("flags did not skip prompts: %q", out.String())
	}
}
