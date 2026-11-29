package environment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/agent"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/volumes"
)

type fakeSandbox struct {
	id     string
	config sandbox.Config
	status sandbox.Status
	starts int
	stops  int
	rests  int
}

func (f *fakeSandbox) ID() string { return f.id }

func (f *fakeSandbox) Inspect(context.Context) (sandbox.Info, error) {
	return sandbox.Info{ID: f.id, Name: f.config.Name, Status: f.status, Labels: f.config.Labels}, nil
}

func (f *fakeSandbox) Start(context.Context) error {
	f.starts++
	f.status = sandbox.StatusRunning
	return nil
}

func (f *fakeSandbox) Stop(context.Context) error {
	f.stops++
	f.status = sandbox.StatusStopped
	return nil
}

func (f *fakeSandbox) Restart(context.Context) error {
	f.rests++
	f.status = sandbox.StatusRunning
	return nil
}

func (f *fakeSandbox) Exec(context.Context, []string, sandbox.ExecOptions) error { return nil }
func (f *fakeSandbox) Shell(context.Context, sandbox.ShellOptions) error         { return nil }

type fakeProvider struct {
	sandboxes      map[string]*fakeSandbox
	volumes        map[string]map[string]string
	creates        int
	removes        []string
	volumeRemovals []string
}

func (p *fakeProvider) Name() string { return "podman" }

func (p *fakeProvider) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{Agents: []string{"opencode"}, Images: image.Supported()}
}

func (p *fakeProvider) CheckAvailability(context.Context) error { return nil }

func (p *fakeProvider) Create(_ context.Context, config sandbox.Config) (sandbox.Sandbox, error) {
	if _, exists := p.sandboxes[config.Name]; exists {
		return nil, errors.New("container already exists")
	}
	target := &fakeSandbox{id: config.Name, config: config, status: sandbox.StatusStopped}
	if p.sandboxes == nil {
		p.sandboxes = make(map[string]*fakeSandbox)
	}
	p.sandboxes[config.Name] = target
	p.creates++
	return target, nil
}

func (p *fakeProvider) Attach(_ context.Context, id string) (sandbox.Sandbox, error) {
	target, ok := p.sandboxes[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", sandbox.ErrNotFound, id)
	}
	return target, nil
}

func (p *fakeProvider) Remove(_ context.Context, id string) error {
	if _, ok := p.sandboxes[id]; !ok {
		return fmt.Errorf("%w: %s", sandbox.ErrNotFound, id)
	}
	delete(p.sandboxes, id)
	p.removes = append(p.removes, id)
	return nil
}

func (p *fakeProvider) EnsureVolume(_ context.Context, name string, labels map[string]string) error {
	if p.volumes == nil {
		p.volumes = make(map[string]map[string]string)
	}
	if existing, ok := p.volumes[name]; ok {
		if existing["environment-id"] != labels["environment-id"] {
			return fmt.Errorf("volume %s belongs to a different environment", name)
		}
		return nil
	}
	p.volumes[name] = map[string]string{"environment-id": labels["environment-id"]}
	return nil
}

func (p *fakeProvider) RemoveVolume(_ context.Context, name string) error {
	if _, ok := p.volumes[name]; !ok {
		return nil
	}
	delete(p.volumes, name)
	p.volumeRemovals = append(p.volumeRemovals, name)
	return nil
}

type fakeAgent struct {
	launches   []agent.LaunchOptions
	versions   int
	installs   int
	configures int
	versionOK  bool
	packages   [][]string
}

func (*fakeAgent) Environment() []string { return []string{"HOME=/state/home"} }

func (f *fakeAgent) EnsurePackages(_ context.Context, _ sandbox.Sandbox, packages []string) error {
	f.packages = append(f.packages, append([]string(nil), packages...))
	return nil
}

func (*fakeAgent) Name() string { return "opencode" }

func (*fakeAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman"}, Images: image.Supported()}
}

func (*fakeAgent) CheckAvailability(context.Context) error { return nil }

func (*fakeAgent) AuthInstructions() []string {
	return []string{"fake auth instructions"}
}

func (f *fakeAgent) Install(context.Context, sandbox.Sandbox) error {
	f.installs++
	f.versionOK = true
	return nil
}

func (f *fakeAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error {
	f.configures++
	return nil
}

func (f *fakeAgent) Launch(_ context.Context, _ sandbox.Sandbox, options agent.LaunchOptions) error {
	f.launches = append(f.launches, options)
	return nil
}

func (f *fakeAgent) Version(context.Context, sandbox.Sandbox) (string, error) {
	f.versions++
	if !f.versionOK {
		return "", errors.New("agent is not installed")
	}
	return "v-test", nil
}

func testManager(t *testing.T) (*Manager, *fakeProvider) {
	manager, provider, _ := testManagerWithAgent(t)
	return manager, provider
}

func testManagerWithAgent(t *testing.T) (*Manager, *fakeProvider, *fakeAgent) {
	t.Helper()

	agentInstance := &fakeAgent{versionOK: true}
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", agentInstance); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	provider := &fakeProvider{sandboxes: make(map[string]*fakeSandbox)}
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", provider); err != nil {
		t.Fatalf("register provider: %v", err)
	}

	return &Manager{
		Store:     Store{Dir: filepath.Join(t.TempDir(), "environments")},
		Agents:    agents,
		Providers: providers,
	}, provider, agentInstance
}

func TestVolumeAuthorizationIsPerEnvironment(t *testing.T) {
	manager, _ := testManager(t)
	if _, err := manager.Create(context.Background(), "first", "opencode", "podman", image.Debian); err != nil {
		t.Fatalf("create first: %v", err)
	}
	if _, err := manager.Create(context.Background(), "second", "opencode", "podman", image.Debian); err != nil {
		t.Fatalf("create second: %v", err)
	}
	project := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}

	mount, err := manager.AddVolume("first", project, "rw")
	if err != nil {
		t.Fatalf("add volume: %v", err)
	}
	if mount.Target != "/workspace/project" || mount.Mode != "rw" {
		t.Fatalf("mount = %+v", mount)
	}
	stored, err := manager.Volumes("first")
	if err != nil || len(stored) != 1 || stored[0].Host != project {
		t.Fatalf("stored mounts = %v, %v", stored, err)
	}
	other, err := manager.Volumes("second")
	if err != nil || len(other) != 0 {
		t.Fatalf("other environment mounts = %v, %v", other, err)
	}

	resolved, err := manager.ResolveMount("first", project)
	if err != nil || resolved.Host != project {
		t.Fatalf("resolve = %+v, %v", resolved, err)
	}
	if _, err := manager.ResolveMount("second", project); !errors.Is(err, volumes.ErrUnauthorized) {
		t.Fatalf("cross-environment resolve error = %v, want ErrUnauthorized", err)
	}

	if err := manager.RemoveVolume("first", project); err != nil {
		t.Fatalf("remove volume: %v", err)
	}
	stored, err = manager.Volumes("first")
	if err != nil || len(stored) != 0 {
		t.Fatalf("mounts after revoke = %v, %v", stored, err)
	}
}

func TestPortAuthorizationsArePerEnvironment(t *testing.T) {
	manager, _ := testManager(t)
	for _, name := range []string{"first", "second"} {
		if _, err := manager.Create(context.Background(), name, "opencode", "podman", image.Debian); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	rule := sandbox.NetworkRule{Name: "mcp", Host: "host.containers.internal", Port: 3000, Protocol: "tcp"}
	if err := manager.AddPort("first", rule); err != nil {
		t.Fatalf("add port: %v", err)
	}
	first, err := manager.Ports("first")
	if err != nil || len(first) != 1 || first[0] != rule {
		t.Fatalf("first ports = %v, %v", first, err)
	}
	second, err := manager.Ports("second")
	if err != nil || len(second) != 0 {
		t.Fatalf("second ports = %v, %v", second, err)
	}
	if err := manager.RemovePort("first", "mcp"); err != nil {
		t.Fatalf("remove port: %v", err)
	}
	first, err = manager.Ports("first")
	if err != nil || len(first) != 0 {
		t.Fatalf("ports after revoke = %v, %v", first, err)
	}
}

func TestRecreateRequiresConsentAndReattachesStateVolume(t *testing.T) {
	ctx := context.Background()
	manager, provider, _ := testManagerWithAgent(t)
	cfg, err := manager.Create(ctx, "recreate", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	original := provider.sandboxes[ContainerName("recreate")]
	project := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}
	if _, err := manager.AddVolume("recreate", project, "rw"); err != nil {
		t.Fatalf("add volume: %v", err)
	}

	plan, err := manager.Recreate(ctx, "recreate", image.Alpine, false)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	summary := plan.Summary()
	for _, want := range []string{"/state", "preserved", "lost", "writable layer", image.Debian, image.Alpine, project} {
		if !strings.Contains(summary, want) {
			t.Fatalf("consent plan %q does not contain %q", summary, want)
		}
	}
	if provider.sandboxes[ContainerName("recreate")] != original || len(provider.removes) != 0 {
		t.Fatal("planning recreation touched the sandbox")
	}
	stored, err := manager.Get("recreate")
	if err != nil || stored.Sandbox.Image != image.Debian {
		t.Fatalf("image changed without consent: %+v, %v", stored, err)
	}

	plan, err = manager.Recreate(ctx, "recreate", image.Alpine, true)
	if err != nil {
		t.Fatalf("recreate: %v", err)
	}
	if plan.ImageFrom != image.Debian || plan.ImageTo != image.Alpine {
		t.Fatalf("plan images = %q -> %q", plan.ImageFrom, plan.ImageTo)
	}
	if len(provider.removes) != 1 || provider.removes[0] != original.ID() {
		t.Fatalf("removals = %v, want only the original sandbox", provider.removes)
	}
	replacement := provider.sandboxes[ContainerName("recreate")]
	if replacement == nil || replacement == original {
		t.Fatalf("replacement sandbox = %+v", replacement)
	}
	if replacement.config.StateVolume != cfg.StateVolume {
		t.Fatalf("state volume = %q, want %q", replacement.config.StateVolume, cfg.StateVolume)
	}
	if replacement.config.Image != image.Alpine {
		t.Fatalf("recreated image = %q, want %q", replacement.config.Image, image.Alpine)
	}
	foundMount := false
	for _, mount := range replacement.config.Mounts {
		if mount.Host == project && mount.Target == "/workspace/project" && mount.Mode == "rw" {
			foundMount = true
		}
	}
	if !foundMount {
		t.Fatalf("recreated mounts = %v, want the authorized mount", replacement.config.Mounts)
	}
	if _, ok := provider.volumes[cfg.StateVolume]; !ok {
		t.Fatal("state volume was not reattached")
	}
	stored, err = manager.Get("recreate")
	if err != nil || stored.Sandbox.Image != image.Alpine {
		t.Fatalf("saved config image = %q, %v", stored.Sandbox.Image, err)
	}
}

func TestCreatePersistsConfigAndCreatesLabelledSandbox(t *testing.T) {
	manager, provider := testManager(t)

	cfg, err := manager.Create(context.Background(), "development", "opencode", "podman", image.Alpine)
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	if cfg.ID == "" || cfg.Name != "development" {
		t.Fatalf("config = %+v", cfg)
	}
	if cfg.Sandbox.Image != image.Alpine {
		t.Fatalf("image = %q, want %q", cfg.Sandbox.Image, image.Alpine)
	}
	if provider.creates != 1 {
		t.Fatalf("creates = %d, want 1", provider.creates)
	}

	loaded, err := manager.Get("development")
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	if loaded.ID != cfg.ID {
		t.Fatalf("persisted id = %q, want %q", loaded.ID, cfg.ID)
	}

	target := provider.sandboxes[cfg.Sandbox.ContainerName]
	if target == nil {
		t.Fatalf("sandbox %q was not created", cfg.Sandbox.ContainerName)
	}
	for key, want := range map[string]string{
		"app": "opodmancode", "managed-by": "opodmancode",
		"environment-id": cfg.ID, "environment-name": cfg.Name,
	} {
		if got := target.config.Labels[key]; got != want {
			t.Fatalf("label %s = %q, want %q", key, got, want)
		}
	}
	if target.config.Name != ContainerName("development") {
		t.Fatalf("sandbox name = %q", target.config.Name)
	}
}

func TestCreateUsesDefaultImageAndRejectsUnsupportedChoices(t *testing.T) {
	manager, _ := testManager(t)

	cfg, err := manager.Create(context.Background(), "default-image", "opencode", "podman", "")
	if err != nil {
		t.Fatalf("create with default image: %v", err)
	}
	if cfg.Sandbox.Image != image.Default() {
		t.Fatalf("image = %q, want %q", cfg.Sandbox.Image, image.Default())
	}

	if _, err := manager.Create(context.Background(), "bad-image", "opencode", "podman", "ubuntu:24.04"); err == nil {
		t.Fatal("expected unsupported image error")
	}
	if _, err := manager.Create(context.Background(), "bad-agent", "claude", "podman", image.Debian); err == nil {
		t.Fatal("expected unsupported agent error")
	}
	if _, err := manager.Create(context.Background(), "bad-provider", "opencode", "docker", image.Debian); err == nil {
		t.Fatal("expected unsupported provider error")
	}
}

func TestCreateRejectsDuplicateNameAndID(t *testing.T) {
	manager, _ := testManager(t)

	if _, err := manager.Create(context.Background(), "development", "opencode", "podman", image.Debian); err != nil {
		t.Fatalf("create first: %v", err)
	}
	if _, err := manager.Create(context.Background(), "development", "opencode", "podman", image.Debian); err == nil {
		t.Fatal("expected duplicate name error")
	}

	cfg, err := manager.Store.Load("development")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	cfg.Name = "copy"
	if err := manager.Store.Save(cfg); err != nil {
		t.Fatalf("save duplicate id config: %v", err)
	}
	if err := manager.Store.EnsureUniqueID(cfg.ID, ""); err == nil {
		t.Fatal("expected duplicate id error")
	}
}

func TestStopStartRestartRemovePreservePersistentSandbox(t *testing.T) {
	manager, provider := testManager(t)

	cfg, err := manager.Create(context.Background(), "work", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	name := cfg.Sandbox.ContainerName

	if err := manager.Start(context.Background(), "work"); err != nil {
		t.Fatalf("start: %v", err)
	}
	target := provider.sandboxes[name]
	if target.starts != 1 || target.status != sandbox.StatusRunning {
		t.Fatalf("sandbox after start = %+v", target)
	}

	if err := manager.Stop(context.Background(), "work"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if target.stops != 1 || target.status != sandbox.StatusStopped {
		t.Fatalf("sandbox after stop = %+v", target)
	}
	if provider.creates != 1 {
		t.Fatalf("creates = %d, want 1 (no recreation)", provider.creates)
	}

	if err := manager.Restart(context.Background(), "work"); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if target.rests != 1 || target.status != sandbox.StatusRunning {
		t.Fatalf("sandbox after restart = %+v", target)
	}

	if err := manager.Remove(context.Background(), "work"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(provider.removes) != 1 || provider.removes[0] != name {
		t.Fatalf("removes = %v, want %q", provider.removes, name)
	}
	if _, err := manager.Get("work"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get after remove = %v, want ErrNotFound", err)
	}
}

func TestPackageManifestIsAppliedByAgent(t *testing.T) {
	manager, _, agentInstance := testManagerWithAgent(t)
	cfg, err := manager.Create(context.Background(), "packages", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	cfg.Packages = []string{"git", "jq"}
	if err := manager.Store.Save(cfg); err != nil {
		t.Fatalf("save manifest: %v", err)
	}

	if _, _, err := manager.EnsureRunning(context.Background(), "packages"); err != nil {
		t.Fatalf("ensure running: %v", err)
	}
	if len(agentInstance.packages) != 1 {
		t.Fatalf("package applications = %d, want 1", len(agentInstance.packages))
	}
	for _, want := range cfg.Packages {
		found := false
		for _, got := range agentInstance.packages[0] {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("package %q was not applied: %v", want, agentInstance.packages[0])
		}
	}
}

func TestAgentEnvDoesNotTouchSandbox(t *testing.T) {
	manager, provider, _ := testManagerWithAgent(t)
	if _, err := manager.Create(context.Background(), "env", "opencode", "podman", image.Debian); err != nil {
		t.Fatalf("create: %v", err)
	}
	target := provider.sandboxes[ContainerName("env")]

	values, err := manager.AgentEnv("env")
	if err != nil {
		t.Fatalf("agent env: %v", err)
	}
	if len(values) != 1 || values[0] != "HOME=/state/home" {
		t.Fatalf("agent env = %v", values)
	}
	if target.starts != 0 || target.stops != 0 {
		t.Fatalf("AgentEnv touched sandbox: %+v", target)
	}
}

func TestStateVolumeIsCreatedOnceAndRemovedOnlyWithEnvironment(t *testing.T) {
	manager, provider := testManager(t)

	cfg, err := manager.Create(context.Background(), "stateful", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	volume := StateVolumeName(cfg.ID)
	if _, ok := provider.volumes[volume]; !ok {
		t.Fatalf("state volume %q was not created: %v", volume, provider.volumes)
	}

	if err := manager.Start(context.Background(), "stateful"); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := manager.Stop(context.Background(), "stateful"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if len(provider.volumeRemovals) != 0 {
		t.Fatalf("state volume removed during lifecycle: %v", provider.volumeRemovals)
	}

	if err := manager.Remove(context.Background(), "stateful"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(provider.volumeRemovals) != 1 || provider.volumeRemovals[0] != volume {
		t.Fatalf("volume removals = %v, want [%s]", provider.volumeRemovals, volume)
	}
	if _, ok := provider.volumes[volume]; ok {
		t.Fatal("state volume still exists after environment removal")
	}
}

func TestEnsureRunningReusesExistingStateVolumeWhenContainerMissing(t *testing.T) {
	manager, provider := testManager(t)
	cfg, err := manager.Create(context.Background(), "recovered", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	volume := StateVolumeName(cfg.ID)

	delete(provider.sandboxes, cfg.Sandbox.ContainerName)
	if _, _, err := manager.EnsureRunning(context.Background(), "recovered"); err != nil {
		t.Fatalf("ensure running: %v", err)
	}
	if _, ok := provider.volumes[volume]; !ok {
		t.Fatalf("state volume %q was lost", volume)
	}
	if provider.creates != 2 {
		t.Fatalf("creates = %d, want 2", provider.creates)
	}
}

func TestAuthInstructionsDoNotTouchSandbox(t *testing.T) {
	manager, provider, _ := testManagerWithAgent(t)
	if _, err := manager.Create(context.Background(), "development", "opencode", "podman", image.Debian); err != nil {
		t.Fatalf("create: %v", err)
	}
	status := provider.sandboxes[ContainerName("development")].status

	lines, err := manager.AuthInstructions("development")
	if err != nil {
		t.Fatalf("auth instructions: %v", err)
	}
	if len(lines) == 0 || lines[0] != "fake auth instructions" {
		t.Fatalf("instructions = %v", lines)
	}
	if provider.sandboxes[ContainerName("development")].status != status {
		t.Fatal("auth instructions changed sandbox state")
	}
}

func TestEnsureRunningInstallsAndConfiguresAgentWhenMissing(t *testing.T) {
	manager, _, agentInstance := testManagerWithAgent(t)
	agentInstance.versionOK = false

	if _, err := manager.Create(context.Background(), "development", "opencode", "podman", image.Debian); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, _, err := manager.EnsureRunning(context.Background(), "development"); err != nil {
		t.Fatalf("ensure running: %v", err)
	}
	if agentInstance.installs != 1 || agentInstance.configures != 1 {
		t.Fatalf("installs = %d, configures = %d", agentInstance.installs, agentInstance.configures)
	}
	if agentInstance.versions < 2 {
		t.Fatalf("version checks = %d, want pre/post-install verification", agentInstance.versions)
	}

	if _, _, err := manager.EnsureRunning(context.Background(), "development"); err != nil {
		t.Fatalf("second ensure running: %v", err)
	}
	if agentInstance.installs != 1 {
		t.Fatalf("installs after reuse = %d, want 1", agentInstance.installs)
	}
}

func TestLaunchForwardsOptionsToAgent(t *testing.T) {
	manager, _, agentInstance := testManagerWithAgent(t)
	if _, err := manager.Create(context.Background(), "development", "opencode", "podman", image.Debian); err != nil {
		t.Fatalf("create: %v", err)
	}

	options := agent.LaunchOptions{WorkingDir: "/workspace/api", Args: []string{"run", "--model", "x"}, TTY: true}
	if err := manager.Launch(context.Background(), "development", options); err != nil {
		t.Fatalf("launch: %v", err)
	}
	if len(agentInstance.launches) != 1 {
		t.Fatalf("launches = %v", agentInstance.launches)
	}
	if agentInstance.launches[0].WorkingDir != options.WorkingDir || !agentInstance.launches[0].TTY {
		t.Fatalf("launch options = %+v", agentInstance.launches[0])
	}
	if strings.Join(agentInstance.launches[0].Args, " ") != "run --model x" {
		t.Fatalf("launch args = %v", agentInstance.launches[0].Args)
	}
}

func TestEnsureRunningReusesSandboxAndCreatesWhenAbsent(t *testing.T) {
	manager, provider := testManager(t)

	cfg, err := manager.Create(context.Background(), "reuse", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	target, loaded, err := manager.EnsureRunning(context.Background(), "reuse")
	if err != nil {
		t.Fatalf("ensure running: %v", err)
	}
	if loaded.ID != cfg.ID || target.ID() != cfg.Sandbox.ContainerName {
		t.Fatalf("loaded = %+v, target = %s", loaded, target.ID())
	}
	if provider.creates != 1 {
		t.Fatalf("creates = %d, want 1", provider.creates)
	}

	delete(provider.sandboxes, cfg.Sandbox.ContainerName)
	target, _, err = manager.EnsureRunning(context.Background(), "reuse")
	if err != nil {
		t.Fatalf("ensure running after loss: %v", err)
	}
	if target.ID() != cfg.Sandbox.ContainerName || provider.creates != 2 {
		t.Fatalf("recreated target = %s, creates = %d", target.ID(), provider.creates)
	}
	if target.(*fakeSandbox).status != sandbox.StatusRunning {
		t.Fatalf("status after ensure = %s, want running", target.(*fakeSandbox).status)
	}
}

func TestStartCreatesMissingSandboxFromExistingConfig(t *testing.T) {
	manager, provider := testManager(t)

	cfg, err := manager.Create(context.Background(), "recovered", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	delete(provider.sandboxes, cfg.Sandbox.ContainerName)

	if err := manager.Start(context.Background(), "recovered"); err != nil {
		t.Fatalf("start after sandbox loss: %v", err)
	}
	if provider.creates != 2 {
		t.Fatalf("creates = %d, want 2", provider.creates)
	}
	target := provider.sandboxes[cfg.Sandbox.ContainerName]
	if target == nil || target.status != sandbox.StatusRunning {
		t.Fatalf("recreated sandbox = %+v", target)
	}
}

func TestListAndInspectReturnAbsentStateWithoutRecreating(t *testing.T) {
	manager, provider := testManager(t)

	cfg, err := manager.Create(context.Background(), "alpha", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	delete(provider.sandboxes, cfg.Sandbox.ContainerName)

	views, err := manager.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(views) != 1 || views[0].Info.Status != sandbox.StatusAbsent {
		t.Fatalf("views = %+v", views)
	}
	view, err := manager.Inspect(context.Background(), "alpha")
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if view.Info.Status != sandbox.StatusAbsent {
		t.Fatalf("inspect status = %q, want absent", view.Info.Status)
	}
	if provider.creates != 1 {
		t.Fatalf("list/inspect recreated sandbox: creates = %d", provider.creates)
	}
}

func TestStorePreservesUnknownFieldsAndPrivatePermissions(t *testing.T) {
	store := Store{Dir: filepath.Join(t.TempDir(), "environments")}
	cfg, err := New("fixture", "opencode", "podman", image.Debian)
	if err != nil {
		t.Fatalf("new config: %v", err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}

	path, err := store.Path("fixture")
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("permissions = %o, want 600", got)
	}

	seed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	seeded := strings.TrimSpace(string(seed))[:len(strings.TrimSpace(string(seed)))-1] + `,"future":true}`
	if err := os.WriteFile(path, []byte(seeded), 0o600); err != nil {
		t.Fatalf("write seed: %v", err)
	}

	loaded, err := store.Load("fixture")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := strings.TrimSpace(string(loaded.UnknownFields()["future"])); got != "true" {
		t.Fatalf("unknown future = %s, want true", got)
	}
	if err := store.Save(loaded); err != nil {
		t.Fatalf("resave: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved: %v", err)
	}
	if !strings.Contains(string(data), `"future": true`) && !strings.Contains(string(data), `"future":true`) {
		t.Fatalf("unknown field not preserved: %s", data)
	}
}
