package environment

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/agent"
	"opodmancode/internal/clipboard"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
)

type fakeSandbox struct {
	id     string
	config sandbox.Config
	status sandbox.Status
	starts int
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
	f.status = sandbox.StatusStopped
	return nil
}
func (f *fakeSandbox) Restart(context.Context) error { return nil }
func (f *fakeSandbox) Exec(context.Context, []string, sandbox.ExecOptions) error {
	return nil
}
func (f *fakeSandbox) Shell(context.Context, sandbox.ShellOptions) error { return nil }

type fakeProvider struct {
	sandboxes map[string]*fakeSandbox
	creates   int
	removes   []string
}

func (p *fakeProvider) Name() string { return "podman" }
func (p *fakeProvider) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{Agents: []string{"opencode", "claude-code"}, Images: image.Supported()}
}
func (p *fakeProvider) CheckAvailability(context.Context) error { return nil }
func (p *fakeProvider) Create(_ context.Context, cfg sandbox.Config) (sandbox.Sandbox, error) {
	if p.sandboxes == nil {
		p.sandboxes = make(map[string]*fakeSandbox)
	}
	if _, exists := p.sandboxes[cfg.Name]; exists {
		return nil, errors.New("container already exists")
	}
	target := &fakeSandbox{id: cfg.Name, config: cfg, status: sandbox.StatusStopped}
	p.sandboxes[cfg.Name] = target
	p.creates++
	return target, nil
}
func (p *fakeProvider) Attach(_ context.Context, id string, expectedLabels map[string]string) (sandbox.Sandbox, error) {
	target, ok := p.sandboxes[id]
	if !ok {
		return nil, sandbox.ErrNotFound
	}
	if err := matchLabels(target.config.Labels, expectedLabels); err != nil {
		return nil, fmt.Errorf("%w: %v", sandbox.ErrOwnershipMismatch, err)
	}
	return target, nil
}
func (p *fakeProvider) Remove(_ context.Context, id string, expectedLabels map[string]string) error {
	target, ok := p.sandboxes[id]
	if !ok {
		return sandbox.ErrNotFound
	}
	if err := matchLabels(target.config.Labels, expectedLabels); err != nil {
		return fmt.Errorf("%w: %v", sandbox.ErrOwnershipMismatch, err)
	}
	delete(p.sandboxes, id)
	p.removes = append(p.removes, id)
	return nil
}

func matchLabels(actual, expected map[string]string) error {
	for key, want := range expected {
		if actual[key] != want {
			return fmt.Errorf("ownership label %s does not match environment config", key)
		}
	}
	return nil
}

type fakeAgent struct {
	versionOK      bool
	launches       []agent.LaunchOptions
	launchOutput   string
	configureCalls []agent.Config
}

func (*fakeAgent) Environment() []string { return []string{"HOME=/root"} }
func (*fakeAgent) Name() string          { return "opencode" }
func (*fakeAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: []string{"podman"}, Images: image.Supported()}
}
func (*fakeAgent) CheckAvailability(context.Context) error { return nil }
func (f *fakeAgent) Install(context.Context, sandbox.Sandbox) error {
	f.versionOK = true
	return nil
}
func (f *fakeAgent) Configure(_ context.Context, _ sandbox.Sandbox, cfg agent.Config) error {
	f.configureCalls = append(f.configureCalls, cfg)
	return nil
}
func (f *fakeAgent) Launch(_ context.Context, _ sandbox.Sandbox, options agent.LaunchOptions) error {
	f.launches = append(f.launches, options)
	if options.Stdout != nil && f.launchOutput != "" {
		_, _ = io.WriteString(options.Stdout, f.launchOutput)
	}
	return nil
}
func (f *fakeAgent) Version(context.Context, sandbox.Sandbox) (string, error) {
	if !f.versionOK {
		return "", errors.New("agent is not installed")
	}
	return "v-test", nil
}

func testManager(t *testing.T) (*Manager, *fakeProvider, *fakeAgent) {
	t.Helper()
	agentInstance := &fakeAgent{versionOK: true}
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", agentInstance); err != nil {
		t.Fatalf("register agent: %v", err)
	}
	provider := &fakeProvider{}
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

func testCreate(t *testing.T, m *Manager, name, dir string) *Config {
	t.Helper()
	cfg, err := m.Create(context.Background(), CreateOptions{
		Name: name, Directory: dir, Agent: "opencode", Provider: "podman", Image: image.Debian, Network: "default",
	})
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	return cfg
}

func TestCreateUsesDirectoryMountAndGeneratedName(t *testing.T) {
	manager, provider, _ := testManager(t)
	dir := t.TempDir()
	cfg, err := manager.Create(context.Background(), CreateOptions{
		Directory: dir, Agent: "opencode", Provider: "podman", Image: image.Debian, Network: "default",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.Contains(cfg.Name, "_") {
		t.Fatalf("generated name = %q, want adjective_animal", cfg.Name)
	}
	if provider.creates != 1 {
		t.Fatalf("creates = %d, want 1", provider.creates)
	}
	created := provider.sandboxes[cfg.Sandbox.ContainerName]
	if created == nil || created.config.Mounts[0].Host != dir || created.config.Mounts[0].Target != "/workspace" {
		t.Fatalf("created container config = %+v", created)
	}
	if created.config.Labels["directory"] != dir || created.config.Labels["environment-name"] != cfg.Name {
		t.Fatalf("container labels = %+v", created.config.Labels)
	}
}

func TestListForDirectoryIncludesParentEnvironments(t *testing.T) {
	manager, _, _ := testManager(t)
	root := t.TempDir()
	child := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}
	parent := testCreate(t, manager, "curious_otter", root)
	own := testCreate(t, manager, "brave_panda", child)
	sibling := filepath.Join(root, "other")
	if err := os.Mkdir(sibling, 0o700); err != nil {
		t.Fatalf("mkdir sibling: %v", err)
	}
	testCreate(t, manager, "swift_fox", sibling)

	views, err := manager.ListForDirectory(context.Background(), child)
	if err != nil {
		t.Fatalf("list for directory: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("views = %d, want 2", len(views))
	}
	if views[0].Config.Name != own.Name || views[1].Config.Name != parent.Name {
		t.Fatalf("views = %q, %q; want own then parent", views[0].Config.Name, views[1].Config.Name)
	}
	for _, view := range views {
		if view.Config.Name == "swift_fox" {
			t.Fatal("sibling environment was listed for child directory")
		}
	}
}

func TestEnsureRunningReusesAndLaunchesAtMappedWorkDir(t *testing.T) {
	manager, provider, agentInstance := testManager(t)
	root := t.TempDir()
	child := filepath.Join(root, "api")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}
	testCreate(t, manager, "curious_otter", root)
	if err := manager.Launch(context.Background(), "curious_otter", agent.LaunchOptions{WorkingDir: "/workspace/api"}); err != nil {
		t.Fatalf("launch: %v", err)
	}
	if err := manager.Launch(context.Background(), "curious_otter", agent.LaunchOptions{WorkingDir: "/workspace/api"}); err != nil {
		t.Fatalf("second launch: %v", err)
	}
	if provider.creates != 1 {
		t.Fatalf("creates = %d, want 1", provider.creates)
	}
	if len(agentInstance.launches) != 2 || agentInstance.launches[0].WorkingDir != "/workspace/api" {
		t.Fatalf("launches = %+v", agentInstance.launches)
	}
}

func TestLaunchForwardsOSC52ToHostClipboard(t *testing.T) {
	manager, _, agentInstance := testManager(t)
	testCreate(t, manager, "curious_otter", t.TempDir())
	recorder := &recordingClipboard{}
	manager.Clipboard = clipboard.Filter{Writer: recorder}
	agentInstance.launchOutput = "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("from agent")) + "\x07"

	var stdout bytes.Buffer
	if err := manager.Launch(context.Background(), "curious_otter", agent.LaunchOptions{
		WorkingDir: "/workspace",
		Stdout:     &stdout,
	}); err != nil {
		t.Fatalf("launch: %v", err)
	}
	if len(recorder.values) != 1 || recorder.values[0] != "from agent" {
		t.Fatalf("clipboard values = %q", recorder.values)
	}
	if stdout.Len() != 0 {
		t.Fatalf("terminal output = %q, want the OSC 52 sequence removed", stdout.String())
	}
}

type recordingClipboard struct {
	values []string
}

func (r *recordingClipboard) Write(text string) error {
	r.values = append(r.values, text)
	return nil
}

func TestRemoveDeletesOnlyOwnedContainerAndConfig(t *testing.T) {
	manager, provider, _ := testManager(t)
	project := t.TempDir()
	marker := filepath.Join(project, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}
	cfg := testCreate(t, manager, "brave_panda", project)
	if err := manager.Remove(context.Background(), cfg.Name); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(provider.removes) != 1 || provider.removes[0] != cfg.Sandbox.ContainerName {
		t.Fatalf("removes = %v", provider.removes)
	}
	if _, err := manager.Get(cfg.Name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("config still present: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("host file was changed: %v", err)
	}
}

func TestRemoveRejectsContainerWithMismatchedEnvironmentLabels(t *testing.T) {
	manager, provider, _ := testManager(t)
	project := t.TempDir()
	cfg := testCreate(t, manager, "brave_panda", project)

	stale := *cfg
	stale.ID = "different-id"
	if err := manager.Store.Save(&stale); err != nil {
		t.Fatalf("save stale config: %v", err)
	}
	if err := manager.Remove(context.Background(), stale.Name); !errors.Is(err, sandbox.ErrOwnershipMismatch) {
		t.Fatalf("remove error = %v, want ErrOwnershipMismatch", err)
	}
	if len(provider.removes) != 0 {
		t.Fatalf("mismatched container was removed: %v", provider.removes)
	}
	if _, err := manager.Get(cfg.Name); err != nil {
		t.Fatalf("environment config was removed: %v", err)
	}
}

func TestCreateRejectsLegacyNameWithoutOverwriting(t *testing.T) {
	manager, provider, _ := testManager(t)
	legacy := `{"version":2,"id":"legacy","name":"old_otter","agent":{"type":"opencode"},"sandbox":{"provider":"podman","image":"debian:12-slim","container_name":"opodmancode-old_otter"},"state_volume":"opodmancode-legacy-state","mounts":[]}`
	path := filepath.Join(manager.Store.Dir, "old_otter.json")
	if err := os.MkdirAll(manager.Store.Dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatalf("write legacy: %v", err)
	}

	_, err := manager.Create(context.Background(), CreateOptions{
		Name: "old_otter", Directory: t.TempDir(), Agent: "opencode", Provider: "podman", Image: image.Debian, Network: "default",
	})
	if err == nil || !strings.Contains(err.Error(), "legacy state-volume config") || !strings.Contains(err.Error(), "choose a different name") {
		t.Fatalf("create error = %v, want legacy-name rejection", err)
	}
	if provider.creates != 0 {
		t.Fatalf("creates = %d, want 0", provider.creates)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read legacy: %v", err)
	}
	if string(got) != legacy {
		t.Fatalf("legacy config was modified: %q", string(got))
	}
}

func TestCreateInactiveProviderIsBlockedBeforeSandboxChanges(t *testing.T) {
	manager, provider, _ := testManager(t)
	if _, err := manager.Create(context.Background(), CreateOptions{
		Directory: t.TempDir(), Agent: "opencode", Provider: "docker", Image: image.Debian,
	}); !errors.Is(err, ErrProviderBlocked) {
		t.Fatalf("docker error = %v, want ErrProviderBlocked", err)
	}
	if provider.creates != 0 || len(provider.sandboxes) != 0 {
		t.Fatalf("blocked create touched provider: %d creates, %v sandboxes", provider.creates, provider.sandboxes)
	}
	configs, err := manager.Store.List()
	if err != nil {
		t.Fatalf("list configs: %v", err)
	}
	if len(configs) != 0 {
		t.Fatalf("blocked create saved configs: %v", configs)
	}
}

func seedInactiveEnvironment(t *testing.T, manager *Manager, name, dir string) *Config {
	t.Helper()
	cfg, err := New(name, dir, "opencode", "docker", image.Debian, "default")
	if err != nil {
		t.Fatalf("new config: %v", err)
	}
	if err := manager.Store.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfg
}

func TestManagerGetListAndLifecycleBlockInactiveProvider(t *testing.T) {
	manager, provider, _ := testManager(t)
	manager.ActiveProvider = "podman"
	dir := t.TempDir()
	cfg := seedInactiveEnvironment(t, manager, "brave_panda", dir)

	if _, err := manager.Get(cfg.Name); !errors.Is(err, ErrProviderBlocked) {
		t.Fatalf("get error = %v, want ErrProviderBlocked", err)
	}
	views, err := manager.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(views) != 0 {
		t.Fatalf("inactive environment was listed: %v", views)
	}
	covering, err := manager.ListForDirectory(context.Background(), dir)
	if err != nil {
		t.Fatalf("list for directory: %v", err)
	}
	if len(covering) != 0 {
		t.Fatalf("inactive environment was listed for directory: %v", covering)
	}
	if _, _, err := manager.EnsureRunning(context.Background(), cfg.Name); !errors.Is(err, ErrProviderBlocked) {
		t.Fatalf("ensure error = %v, want ErrProviderBlocked", err)
	}
	if err := manager.Start(context.Background(), cfg.Name); !errors.Is(err, ErrProviderBlocked) {
		t.Fatalf("start error = %v, want ErrProviderBlocked", err)
	}
	if err := manager.Remove(context.Background(), cfg.Name); !errors.Is(err, ErrProviderBlocked) {
		t.Fatalf("remove error = %v, want ErrProviderBlocked", err)
	}
	if provider.creates != 0 || len(provider.removes) != 0 {
		t.Fatalf("blocked operations touched provider: creates=%d removes=%v", provider.creates, provider.removes)
	}
	if _, err := manager.Store.Load(cfg.Name); err != nil {
		t.Fatalf("blocked operations removed config: %v", err)
	}
}

func TestEnsureRunningPassesGitConfigToAgent(t *testing.T) {
	manager, _, agentInstance := testManager(t)
	manager.Git = GitConfig{UserName: "Luidson Lima", UserEmail: "luidson@example.com"}
	testCreate(t, manager, "curious_otter", t.TempDir())

	if _, _, err := manager.EnsureRunning(context.Background(), "curious_otter"); err != nil {
		t.Fatalf("EnsureRunning: %v", err)
	}
	if len(agentInstance.configureCalls) == 0 {
		t.Fatal("agent was not configured")
	}
	var gotName, gotEmail string
	for _, call := range agentInstance.configureCalls {
		if raw, ok := call.Settings["git.user.name"]; ok {
			_ = json.Unmarshal(raw, &gotName)
		}
		if raw, ok := call.Settings["git.user.email"]; ok {
			_ = json.Unmarshal(raw, &gotEmail)
		}
	}
	if gotName != "Luidson Lima" || gotEmail != "luidson@example.com" {
		t.Fatalf("git settings = name:%q email:%q", gotName, gotEmail)
	}
}
