package environment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"opodmancode/internal/agent"
	"opodmancode/internal/app"
	"opodmancode/internal/config"
	"opodmancode/internal/image"
	"opodmancode/internal/names"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/volumes"
)

// View combines stored environment settings with observed sandbox state.
type View struct {
	Config *Config
	Info   sandbox.Info
}

// CreateOptions are the creation-time choices for a directory environment.
type CreateOptions struct {
	Name      string
	Directory string
	Agent     string
	Provider  string
	Image     string
	Network   string
}

// ClipboardFilter forwards clipboard writes from an agent's terminal output to
// the host. It is optional; core stays independent of the implementation.
type ClipboardFilter interface {
	Wrap(out io.Writer) io.Writer
}

// GitConfig carries git identity to provision inside sandboxes.
type GitConfig struct {
	UserName  string
	UserEmail string
}

// IsZero reports whether no git identity is configured.
func (g GitConfig) IsZero() bool {
	return g.UserName == "" && g.UserEmail == ""
}

// Manager coordinates environment config and provider lifecycle actions.
// It depends only on core interfaces and registries.
type Manager struct {
	Store          Store
	Agents         *registry.Registry[agent.Agent]
	Providers      *registry.Registry[sandbox.SandboxProvider]
	ActiveProvider string
	Clipboard      ClipboardFilter
	Git            GitConfig
}

// Create validates a new environment, creates its persistent container, then
// saves the config. Failed creation rolls back the container.
func (m *Manager) Create(ctx context.Context, options CreateOptions) (*Config, error) {
	if err := volumes.ValidateStoredDirectory(options.Directory); err != nil {
		return nil, fmt.Errorf("environment directory: %w", err)
	}
	if options.Image == "" {
		options.Image = image.Default()
	}
	if options.Network == "" {
		options.Network = "default"
	}
	if err := config.ValidateNetwork(options.Network); err != nil {
		return nil, err
	}
	a, provider, err := m.resolveAdapters(options.Agent, options.Provider)
	if err != nil {
		return nil, err
	}
	if err := app.CheckCompatibility(a, provider, options.Image); err != nil {
		return nil, err
	}
	if err := provider.CheckAvailability(ctx); err != nil {
		return nil, fmt.Errorf("check %s availability: %w", provider.Name(), err)
	}

	name := options.Name
	if name == "" {
		used, err := m.Store.Names()
		if err != nil {
			return nil, err
		}
		name, err = names.Generate(func(candidate string) bool { return used[candidate] })
		if err != nil {
			return nil, err
		}
	}
	if _, err := m.Store.Load(name); err == nil {
		return nil, fmt.Errorf("environment %q already exists", name)
	} else if errors.Is(err, ErrLegacy) {
		return nil, fmt.Errorf("environment %q uses an unsupported legacy state-volume config and cannot be reused; leave it untouched and choose a different name", name)
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	cfg, err := New(name, options.Directory, options.Agent, options.Provider, options.Image, options.Network)
	if err != nil {
		return nil, err
	}
	if err := m.Store.EnsureUniqueID(cfg.ID, ""); err != nil {
		return nil, err
	}
	target, err := provider.Create(ctx, cfg.SandboxConfig())
	if err != nil {
		return nil, fmt.Errorf("create sandbox for %s: %w", name, err)
	}
	if err := m.Store.Save(cfg); err != nil {
		if removeErr := provider.Remove(ctx, target.ID(), cfg.Labels()); removeErr != nil {
			return nil, fmt.Errorf("save environment %s: %v (rollback failed: remove container: %v)", name, err, removeErr)
		}
		return nil, fmt.Errorf("save environment %s: %w", name, err)
	}
	return cfg, nil
}

// Get loads one environment config when it belongs to the active provider.
func (m *Manager) Get(name string) (*Config, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return nil, err
	}
	if err := m.checkProviderActive(cfg.Sandbox.Provider); err != nil {
		return nil, err
	}
	return cfg, nil
}

// List returns active-provider environments with best-effort sandbox status.
func (m *Manager) List(ctx context.Context) ([]View, error) {
	configs, err := m.Store.List()
	if err != nil {
		return nil, err
	}
	active := m.activeProvider()
	views := make([]View, 0, len(configs))
	for _, cfg := range configs {
		if cfg.Sandbox.Provider != active {
			continue
		}
		view, err := m.view(ctx, cfg)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

// ListForDirectory returns active-provider environments that cover dir, ordered
// by directory depth (deepest first) and then name.
func (m *Manager) ListForDirectory(ctx context.Context, dir string) ([]View, error) {
	views, err := m.List(ctx)
	if err != nil {
		return nil, err
	}
	covering := make([]View, 0, len(views))
	for _, view := range views {
		if view.Config.Covers(dir) {
			covering = append(covering, view)
		}
	}
	sortViews(covering)
	return covering, nil
}

func sortViews(views []View) {
	for i := 1; i < len(views); i++ {
		for j := i; j > 0; j-- {
			left, right := views[j-1], views[j]
			if depth(left.Config.Directory) > depth(right.Config.Directory) ||
				(depth(left.Config.Directory) == depth(right.Config.Directory) && left.Config.Name <= right.Config.Name) {
				break
			}
			views[j-1], views[j] = right, left
		}
	}
}

// Inspect returns full config and observed sandbox state for one environment.
func (m *Manager) Inspect(ctx context.Context, name string) (View, error) {
	cfg, err := m.Get(name)
	if err != nil {
		return View{}, err
	}
	return m.view(ctx, cfg)
}

func (m *Manager) view(ctx context.Context, cfg *Config) (View, error) {
	view := View{Config: cfg, Info: sandbox.Info{
		Name:   cfg.Sandbox.ContainerName,
		Status: sandbox.StatusAbsent,
	}}
	_, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
	if err != nil {
		return View{}, fmt.Errorf("environment %s: %w", cfg.Name, err)
	}
	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName, cfg.Labels())
	if errors.Is(err, sandbox.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return View{}, fmt.Errorf("attach sandbox for %s: %w", cfg.Name, err)
	}
	info, err := target.Inspect(ctx)
	if err != nil {
		return View{}, fmt.Errorf("inspect sandbox for %s: %w", cfg.Name, err)
	}
	view.Info = info
	return view, nil
}

// EnsureRunning resolves an environment to a running managed sandbox.
func (m *Manager) EnsureRunning(ctx context.Context, name string) (sandbox.Sandbox, *Config, error) {
	cfg, err := m.Get(name)
	if err != nil {
		return nil, nil, err
	}
	a, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
	if err != nil {
		return nil, nil, err
	}
	if err := app.CheckCompatibility(a, provider, cfg.Sandbox.Image); err != nil {
		return nil, nil, err
	}
	if err := provider.CheckAvailability(ctx); err != nil {
		return nil, nil, fmt.Errorf("check %s availability: %w", provider.Name(), err)
	}

	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName, cfg.Labels())
	if errors.Is(err, sandbox.ErrNotFound) {
		target, err = provider.Create(ctx, cfg.SandboxConfig())
		if err != nil {
			return nil, nil, fmt.Errorf("create sandbox for %s: %w", name, err)
		}
	} else if err != nil {
		return nil, nil, fmt.Errorf("attach sandbox for %s: %w", name, err)
	}

	info, err := target.Inspect(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("inspect sandbox for %s: %w", name, err)
	}
	if info.Status != sandbox.StatusRunning {
		if err := target.Start(ctx); err != nil {
			return nil, nil, fmt.Errorf("start sandbox for %s: %w", name, err)
		}
	}
	if err := ensureAgentReady(ctx, a, cfg, target, m.Git); err != nil {
		return nil, nil, fmt.Errorf("agent %s in environment %s is not ready: %w", cfg.Agent.Type, name, err)
	}
	return target, cfg, nil
}

func ensureAgentReady(ctx context.Context, a agent.Agent, cfg *Config, target sandbox.Sandbox, git GitConfig) error {
	agentConfig := agent.Config{Version: cfg.Agent.Version}
	if !git.IsZero() {
		agentConfig.Settings = gitSettings(git)
	}
	if _, err := a.Version(ctx, target); err == nil {
		if err := a.Configure(ctx, target, agentConfig); err != nil {
			return fmt.Errorf("configure agent: %w", err)
		}
		return nil
	}
	if err := a.Install(ctx, target); err != nil {
		return fmt.Errorf("install agent: %w", err)
	}
	if err := a.Configure(ctx, target, agentConfig); err != nil {
		return fmt.Errorf("configure agent: %w", err)
	}
	if _, err := a.Version(ctx, target); err != nil {
		return fmt.Errorf("verify agent: %w", err)
	}
	return nil
}

func gitSettings(git GitConfig) map[string]json.RawMessage {
	settings := map[string]json.RawMessage{}
	if git.UserName != "" {
		if data, err := json.Marshal(git.UserName); err == nil {
			settings["git.user.name"] = data
		}
	}
	if git.UserEmail != "" {
		if data, err := json.Marshal(git.UserEmail); err == nil {
			settings["git.user.email"] = data
		}
	}
	return settings
}

// AgentEnv returns the agent's process environment. It never touches a sandbox.
func (m *Manager) AgentEnv(name string) ([]string, error) {
	cfg, err := m.Get(name)
	if err != nil {
		return nil, err
	}
	a, err := m.Agents.Resolve(cfg.Agent.Type)
	if err != nil {
		return nil, fmt.Errorf("resolve agent %s: %w", cfg.Agent.Type, err)
	}
	provider, ok := a.(agent.EnvProvider)
	if !ok {
		return nil, nil
	}
	return append([]string(nil), provider.Environment()...), nil
}

// Launch resolves an environment to a running sandbox and launches its agent.
func (m *Manager) Launch(ctx context.Context, name string, options agent.LaunchOptions) error {
	target, cfg, err := m.EnsureRunning(ctx, name)
	if err != nil {
		return err
	}
	a, err := m.Agents.Resolve(cfg.Agent.Type)
	if err != nil {
		return fmt.Errorf("resolve agent %s: %w", cfg.Agent.Type, err)
	}
	if m.Clipboard != nil && options.Stdout != nil {
		wrapped := m.Clipboard.Wrap(options.Stdout)
		options.Stdout = wrapped
		if flusher, ok := wrapped.(interface{ Flush() error }); ok {
			defer func() { _ = flusher.Flush() }()
		}
	}
	if err := a.Launch(ctx, target, options); err != nil {
		return fmt.Errorf("launch agent %s: %w", cfg.Agent.Type, err)
	}
	return nil
}

// Start creates the sandbox if absent and starts it when stopped.
func (m *Manager) Start(ctx context.Context, name string) error {
	cfg, err := m.Get(name)
	if err != nil {
		return err
	}
	_, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
	if err != nil {
		return err
	}
	if err := provider.CheckAvailability(ctx); err != nil {
		return fmt.Errorf("check %s availability: %w", provider.Name(), err)
	}
	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName, cfg.Labels())
	if errors.Is(err, sandbox.ErrNotFound) {
		target, err = provider.Create(ctx, cfg.SandboxConfig())
		if err != nil {
			return fmt.Errorf("create sandbox for %s: %w", name, err)
		}
	} else if err != nil {
		return fmt.Errorf("attach sandbox for %s: %w", name, err)
	}
	info, err := target.Inspect(ctx)
	if err != nil {
		return fmt.Errorf("inspect sandbox for %s: %w", name, err)
	}
	if info.Status == sandbox.StatusRunning {
		return nil
	}
	if err := target.Start(ctx); err != nil {
		return fmt.Errorf("start sandbox for %s: %w", name, err)
	}
	return nil
}

// Stop stops a running sandbox without discarding its writable layer.
func (m *Manager) Stop(ctx context.Context, name string) error {
	target, provider, cfg, err := m.attach(ctx, name)
	if err != nil {
		return err
	}
	if err := provider.CheckAvailability(ctx); err != nil {
		return fmt.Errorf("check %s availability: %w", provider.Name(), err)
	}
	info, err := target.Inspect(ctx)
	if err != nil {
		return fmt.Errorf("inspect sandbox for %s: %w", cfg.Name, err)
	}
	if info.Status == sandbox.StatusAbsent {
		return fmt.Errorf("sandbox for %s is absent", name)
	}
	if err := target.Stop(ctx); err != nil {
		return fmt.Errorf("stop sandbox for %s: %w", name, err)
	}
	return nil
}

// Restart restarts an existing managed sandbox.
func (m *Manager) Restart(ctx context.Context, name string) error {
	target, provider, _, err := m.attach(ctx, name)
	if err != nil {
		return err
	}
	if err := provider.CheckAvailability(ctx); err != nil {
		return fmt.Errorf("check %s availability: %w", provider.Name(), err)
	}
	if err := target.Restart(ctx); err != nil {
		return fmt.Errorf("restart sandbox for %s: %w", name, err)
	}
	return nil
}

// Remove deletes only the managed container and its config. Host files are
// never touched.
func (m *Manager) Remove(ctx context.Context, name string) error {
	cfg, err := m.Get(name)
	if err != nil {
		return err
	}
	_, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
	if err != nil {
		return err
	}
	if err := provider.CheckAvailability(ctx); err != nil {
		return fmt.Errorf("check %s availability: %w", provider.Name(), err)
	}
	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName, cfg.Labels())
	if err == nil {
		if err := provider.Remove(ctx, target.ID(), cfg.Labels()); err != nil {
			return fmt.Errorf("remove sandbox for %s: %w", name, err)
		}
	} else if !errors.Is(err, sandbox.ErrNotFound) {
		return fmt.Errorf("attach sandbox for %s: %w", name, err)
	}
	return m.Store.Delete(name)
}

func (m *Manager) attach(ctx context.Context, name string) (sandbox.Sandbox, sandbox.SandboxProvider, *Config, error) {
	cfg, err := m.Get(name)
	if err != nil {
		return nil, nil, nil, err
	}
	_, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
	if err != nil {
		return nil, nil, nil, err
	}
	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName, cfg.Labels())
	if errors.Is(err, sandbox.ErrNotFound) {
		return nil, nil, nil, fmt.Errorf("sandbox for %s is absent", name)
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("attach sandbox for %s: %w", name, err)
	}
	return target, provider, cfg, nil
}

func (m *Manager) activeProvider() string {
	if m.ActiveProvider == "" {
		return "podman"
	}
	return m.ActiveProvider
}

func (m *Manager) checkProviderActive(providerName string) error {
	active := m.activeProvider()
	if providerName != active {
		return fmt.Errorf("%w: environment provider %q is not selectable while %q is the active provider; run `opodmancode config provider %s` to switch", ErrProviderBlocked, providerName, active, providerName)
	}
	return nil
}

func (m *Manager) resolveAdapters(agentName, providerName string) (agent.Agent, sandbox.SandboxProvider, error) {
	if err := m.checkProviderActive(providerName); err != nil {
		return nil, nil, err
	}
	a, err := m.Agents.Resolve(agentName)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve agent %s: %w", agentName, err)
	}
	p, err := m.Providers.Resolve(providerName)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve provider %s: %w", providerName, err)
	}
	return a, p, nil
}
