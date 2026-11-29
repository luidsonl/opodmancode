package environment

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"opodmancode/internal/agent"
	"opodmancode/internal/app"
	"opodmancode/internal/image"
	"opodmancode/internal/network"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/volumes"
)

// View combines stored environment settings with observed sandbox state.
type View struct {
	Config *Config
	Info   sandbox.Info
}

// Manager coordinates environment config and provider lifecycle actions.
// It depends only on core interfaces and registries.
type Manager struct {
	Store     Store
	Agents    *registry.Registry[agent.Agent]
	Providers *registry.Registry[sandbox.SandboxProvider]
}

// Create validates a new environment, creates its persistent sandbox, then
// saves the config. Failed creation rolls back config and container state.
func (m *Manager) Create(ctx context.Context, name, agentName, providerName, imageName string) (*Config, error) {
	if imageName == "" {
		imageName = image.Default()
	}
	a, p, err := m.resolveAdapters(agentName, providerName)
	if err != nil {
		return nil, err
	}
	if err := app.CheckCompatibility(a, p, imageName); err != nil {
		return nil, err
	}
	if err := p.CheckAvailability(ctx); err != nil {
		return nil, fmt.Errorf("check %s availability: %w", p.Name(), err)
	}

	cfg, err := New(name, agentName, providerName, imageName)
	if err != nil {
		return nil, err
	}
	if _, err := m.Store.Load(name); err == nil {
		return nil, fmt.Errorf("environment %q already exists", name)
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if err := m.Store.EnsureUniqueID(cfg.ID, ""); err != nil {
		return nil, err
	}
	if err := m.ensureStateVolume(ctx, p, cfg); err != nil {
		return nil, err
	}

	target, err := p.Create(ctx, cfg.SandboxConfig())
	if err != nil {
		return nil, fmt.Errorf("create sandbox for %s: %w", name, err)
	}
	if err := m.Store.Save(cfg); err != nil {
		var rollback []error
		if removeErr := p.Remove(ctx, target.ID()); removeErr != nil {
			rollback = append(rollback, fmt.Errorf("remove container: %w", removeErr))
		}
		if volumeErr := p.RemoveVolume(ctx, cfg.StateVolume); volumeErr != nil {
			rollback = append(rollback, fmt.Errorf("remove state volume: %w", volumeErr))
		}
		if len(rollback) != 0 {
			return nil, fmt.Errorf("save environment %s: %v (rollback failed: %v)", name, err, rollback)
		}
		return nil, fmt.Errorf("save environment %s: %w", name, err)
	}
	return cfg, nil
}

func (m *Manager) ensureStateVolume(ctx context.Context, provider sandbox.SandboxProvider, cfg *Config) error {
	if cfg.StateVolume == "" {
		return fmt.Errorf("environment %s has no state volume", cfg.Name)
	}
	if err := provider.EnsureVolume(ctx, cfg.StateVolume, cfg.Labels()); err != nil {
		return fmt.Errorf("ensure state volume for %s: %w", cfg.Name, err)
	}
	return nil
}

// Get loads one environment config.
func (m *Manager) Get(name string) (*Config, error) {
	return m.Store.Load(name)
}

// Volumes returns the host directories authorized for an environment.
func (m *Manager) Volumes(name string) ([]sandbox.Mount, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return nil, err
	}
	return append([]sandbox.Mount(nil), cfg.Mounts...), nil
}

// AddVolume canonicalizes a host directory, validates it against the
// environment's existing mounts, and saves the authorization.
func (m *Manager) AddVolume(name, hostPath, mode string) (sandbox.Mount, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return sandbox.Mount{}, err
	}
	mount, err := volumes.Authorize(cfg.Mounts, hostPath, mode)
	if err != nil {
		return sandbox.Mount{}, err
	}
	cfg.Mounts = append(append([]sandbox.Mount(nil), cfg.Mounts...), mount)
	if err := cfg.Validate(); err != nil {
		return sandbox.Mount{}, err
	}
	if err := m.Store.Save(cfg); err != nil {
		return sandbox.Mount{}, err
	}
	return mount, nil
}

// RemoveVolume revokes one previously authorized host directory.
func (m *Manager) RemoveVolume(name, hostPath string) error {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return err
	}
	host, err := volumes.Canonicalize(hostPath)
	if err != nil {
		return err
	}
	remaining := make([]sandbox.Mount, 0, len(cfg.Mounts))
	found := false
	for _, mount := range cfg.Mounts {
		if filepath.Clean(mount.Host) == host {
			found = true
			continue
		}
		remaining = append(remaining, mount)
	}
	if !found {
		return fmt.Errorf("%w: %s", volumes.ErrUnauthorized, host)
	}
	cfg.Mounts = remaining
	return m.Store.Save(cfg)
}

// ResolveMount returns the mount that authorizes hostPath, or ErrUnauthorized.
func (m *Manager) ResolveMount(name, hostPath string) (sandbox.Mount, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return sandbox.Mount{}, err
	}
	return volumes.Resolve(cfg.Mounts, hostPath)
}

// Ports returns the destination rules authorized for an environment. Rules are
// declarative policy until Q-01 is resolved; they are not enforcement.
func (m *Manager) Ports(name string) ([]sandbox.NetworkRule, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return nil, err
	}
	return append([]sandbox.NetworkRule(nil), cfg.Network.Services...), nil
}

// AddPort validates and stores one destination rule for an environment.
func (m *Manager) AddPort(name string, rule sandbox.NetworkRule) error {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return err
	}
	rules, err := network.Add(cfg.Network.Services, rule)
	if err != nil {
		return err
	}
	cfg.Network.Services = rules
	return m.Store.Save(cfg)
}

// RemovePort revokes one destination rule by name.
func (m *Manager) RemovePort(name, ruleName string) error {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return err
	}
	rules, err := network.Remove(cfg.Network.Services, ruleName)
	if err != nil {
		return err
	}
	cfg.Network.Services = rules
	return m.Store.Save(cfg)
}

// RecreatePlan describes the immutable changes that recreation would apply and
// the data it preserves or loses. It is returned before any sandbox is touched.
type RecreatePlan struct {
	Name      string
	ImageFrom string
	ImageTo   string
	Mounts    []sandbox.Mount
	Preserved []string
	Lost      []string
}

// Summary renders the consent message. Callers must show it before asking for
// confirmation; declining leaves the existing container untouched.
func (p RecreatePlan) Summary() string {
	var out strings.Builder
	fmt.Fprintf(&out, "recreation plan for environment %q:\n", p.Name)
	fmt.Fprintf(&out, "  image: %s -> %s\n", p.ImageFrom, p.ImageTo)
	if len(p.Mounts) == 0 {
		out.WriteString("  mounts: none\n")
	}
	for _, mount := range p.Mounts {
		fmt.Fprintf(&out, "  mount: %s -> %s (%s)\n", mount.Host, mount.Target, mount.Mode)
	}
	out.WriteString("  preserved: " + strings.Join(p.Preserved, "; ") + "\n")
	out.WriteString("  lost: " + strings.Join(p.Lost, "; ") + "\n")
	return out.String()
}

// PlanRecreate builds a recreation plan without resolving adapters, checking
// the provider, or touching a sandbox.
func (m *Manager) PlanRecreate(name, imageOverride string) (*RecreatePlan, *Config, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return nil, nil, err
	}
	desired := *cfg
	desired.Mounts = append([]sandbox.Mount(nil), cfg.Mounts...)
	desired.Packages = append([]string(nil), cfg.Packages...)
	desired.Network.Services = append([]sandbox.NetworkRule(nil), cfg.Network.Services...)
	if imageOverride != "" {
		if err := image.Validate(imageOverride); err != nil {
			return nil, nil, err
		}
		desired.Sandbox.Image = imageOverride
	}
	if err := desired.Validate(); err != nil {
		return nil, nil, err
	}
	a, provider, err := m.resolveAdapters(desired.Agent.Type, desired.Sandbox.Provider)
	if err != nil {
		return nil, nil, err
	}
	if err := app.CheckCompatibility(a, provider, desired.Sandbox.Image); err != nil {
		return nil, nil, err
	}

	plan := &RecreatePlan{
		Name:      desired.Name,
		ImageFrom: cfg.Sandbox.Image,
		ImageTo:   desired.Sandbox.Image,
		Mounts:    append([]sandbox.Mount(nil), desired.Mounts...),
		Preserved: []string{
			"/state: agent binaries, configuration, credentials, caches, and user-installed tools",
			"authorized host bind mounts: data on the host path is unchanged",
		},
		Lost: []string{
			"data written to the container writable layer outside /state",
			"system packages outside the packages manifest; bootstrap prerequisites are reinstalled from the image",
		},
	}
	return plan, &desired, nil
}

// Recreate applies a consent-gated change to immutable sandbox settings. With
// consent false it only returns the plan; with consent true it removes only the
// environment's owned container and creates a replacement with the same state
// volume. The config is saved only after the replacement exists.
func (m *Manager) Recreate(ctx context.Context, name, imageOverride string, consent bool) (*RecreatePlan, error) {
	plan, desired, err := m.PlanRecreate(name, imageOverride)
	if err != nil {
		return nil, err
	}
	if !consent {
		return plan, nil
	}

	_, provider, err := m.resolveAdapters(desired.Agent.Type, desired.Sandbox.Provider)
	if err != nil {
		return nil, err
	}
	if err := provider.CheckAvailability(ctx); err != nil {
		return nil, fmt.Errorf("check %s availability: %w", provider.Name(), err)
	}
	if err := m.ensureStateVolume(ctx, provider, desired); err != nil {
		return nil, err
	}

	existing, err := provider.Attach(ctx, desired.Sandbox.ContainerName)
	if err == nil {
		if err := provider.Remove(ctx, existing.ID()); err != nil {
			return nil, fmt.Errorf("remove sandbox for %s: %w", name, err)
		}
	} else if !errors.Is(err, sandbox.ErrNotFound) {
		return nil, fmt.Errorf("attach sandbox for %s: %w", name, err)
	}

	replacement, err := provider.Create(ctx, desired.SandboxConfig())
	if err != nil {
		return nil, fmt.Errorf("create recreated sandbox for %s: %w", name, err)
	}
	if err := m.Store.Save(desired); err != nil {
		var rollback []error
		if removeErr := provider.Remove(ctx, replacement.ID()); removeErr != nil {
			rollback = append(rollback, fmt.Errorf("remove replacement container: %w", removeErr))
		}
		if len(rollback) != 0 {
			return nil, fmt.Errorf("save environment %s: %v (rollback failed: %v)", name, err, rollback)
		}
		return nil, fmt.Errorf("save environment %s: %w", name, err)
	}
	return plan, nil
}

// List returns environments with best-effort sandbox status.
func (m *Manager) List(ctx context.Context) ([]View, error) {
	configs, err := m.Store.List()
	if err != nil {
		return nil, err
	}

	views := make([]View, 0, len(configs))
	for _, cfg := range configs {
		view := View{Config: cfg, Info: sandbox.Info{
			Name:   cfg.Sandbox.ContainerName,
			Status: sandbox.StatusAbsent,
		}}
		_, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
		if err != nil {
			return nil, fmt.Errorf("environment %s: %w", cfg.Name, err)
		}
		target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName)
		if err == nil {
			info, err := target.Inspect(ctx)
			if err != nil {
				return nil, fmt.Errorf("inspect sandbox for %s: %w", cfg.Name, err)
			}
			view.Info = info
		} else if !errors.Is(err, sandbox.ErrNotFound) {
			return nil, fmt.Errorf("attach sandbox for %s: %w", cfg.Name, err)
		}
		views = append(views, view)
	}
	return views, nil
}

// Inspect returns full config and observed sandbox state for one environment.
func (m *Manager) Inspect(ctx context.Context, name string) (View, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return View{}, err
	}
	_, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
	if err != nil {
		return View{}, err
	}

	view := View{Config: cfg, Info: sandbox.Info{
		Name:   cfg.Sandbox.ContainerName,
		Status: sandbox.StatusAbsent,
	}}
	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName)
	if errors.Is(err, sandbox.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return View{}, fmt.Errorf("attach sandbox for %s: %w", name, err)
	}
	info, err := target.Inspect(ctx)
	if err != nil {
		return View{}, fmt.Errorf("inspect sandbox for %s: %w", name, err)
	}
	view.Info = info
	return view, nil
}

// EnsureRunning resolves an environment to a running managed sandbox without
// creating a disposable container. It is the shared path used by exec, shell,
// and agent launches.
func (m *Manager) EnsureRunning(ctx context.Context, name string) (sandbox.Sandbox, *Config, error) {
	cfg, err := m.Store.Load(name)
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

	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName)
	if errors.Is(err, sandbox.ErrNotFound) {
		if err := m.ensureStateVolume(ctx, provider, cfg); err != nil {
			return nil, nil, err
		}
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
	if err := ensureAgentReady(ctx, a, cfg, target); err != nil {
		return nil, nil, fmt.Errorf("agent %s in environment %s is not ready: %w", cfg.Agent.Type, name, err)
	}
	if err := ensurePackages(ctx, a, cfg, target); err != nil {
		return nil, nil, fmt.Errorf("agent %s in environment %s has an unusable package manifest: %w", cfg.Agent.Type, name, err)
	}
	return target, cfg, nil
}

func ensurePackages(ctx context.Context, a agent.Agent, cfg *Config, target sandbox.Sandbox) error {
	if len(cfg.Packages) == 0 {
		return nil
	}
	installer, ok := a.(agent.PackageInstaller)
	if !ok {
		return fmt.Errorf("agent %s does not support package manifests", cfg.Agent.Type)
	}
	return installer.EnsurePackages(ctx, target, append([]string(nil), cfg.Packages...))
}

// AgentEnv returns the agent's volume-backed environment variables. It never
// touches a sandbox, so CLI commands can pass them to exec and shell sessions.
func (m *Manager) AgentEnv(name string) ([]string, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return nil, err
	}
	a, err := m.Agents.Resolve(cfg.Agent.Type)
	if err != nil {
		return nil, fmt.Errorf("resolve agent %s: %w", cfg.Agent.Type, err)
	}
	stateful, ok := a.(agent.StateEnv)
	if !ok {
		return nil, nil
	}
	return append([]string(nil), stateful.Environment()...), nil
}

func ensureAgentReady(ctx context.Context, a agent.Agent, cfg *Config, target sandbox.Sandbox) error {
	if _, err := a.Version(ctx, target); err == nil {
		return nil
	}
	if err := a.Install(ctx, target); err != nil {
		return fmt.Errorf("install agent: %w", err)
	}
	if err := a.Configure(ctx, target, agent.Config{Version: cfg.Agent.Version}); err != nil {
		return fmt.Errorf("configure agent: %w", err)
	}
	if _, err := a.Version(ctx, target); err != nil {
		return fmt.Errorf("verify agent: %w", err)
	}
	return nil
}

// AuthInstructions returns adapter-owned guidance for in-sandbox login. It
// resolves the environment's agent without creating or starting a sandbox.
func (m *Manager) AuthInstructions(name string) ([]string, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return nil, err
	}
	a, err := m.Agents.Resolve(cfg.Agent.Type)
	if err != nil {
		return nil, fmt.Errorf("resolve agent %s: %w", cfg.Agent.Type, err)
	}
	guide, ok := a.(agent.AuthGuide)
	if !ok {
		return nil, fmt.Errorf("agent %s does not provide in-sandbox authentication guidance", cfg.Agent.Type)
	}
	return guide.AuthInstructions(), nil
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
	if err := a.Launch(ctx, target, options); err != nil {
		return fmt.Errorf("launch agent %s: %w", cfg.Agent.Type, err)
	}
	return nil
}

// Start creates the sandbox if absent and starts it when stopped.
func (m *Manager) Start(ctx context.Context, name string) error {
	cfg, err := m.Store.Load(name)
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

	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName)
	if errors.Is(err, sandbox.ErrNotFound) {
		if err := m.ensureStateVolume(ctx, provider, cfg); err != nil {
			return err
		}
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

// Remove deletes the managed container and then its config. It never removes
// an unowned container.
func (m *Manager) Remove(ctx context.Context, name string) error {
	cfg, err := m.Store.Load(name)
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

	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName)
	if err == nil {
		if err := provider.Remove(ctx, target.ID()); err != nil {
			return fmt.Errorf("remove sandbox for %s: %w", name, err)
		}
	} else if !errors.Is(err, sandbox.ErrNotFound) {
		return fmt.Errorf("attach sandbox for %s: %w", name, err)
	}

	if err := provider.RemoveVolume(ctx, cfg.StateVolume); err != nil {
		return fmt.Errorf("remove state volume for %s: %w", name, err)
	}
	if err := m.Store.Delete(name); err != nil {
		return err
	}
	return nil
}

func (m *Manager) attach(ctx context.Context, name string) (sandbox.Sandbox, sandbox.SandboxProvider, *Config, error) {
	cfg, err := m.Store.Load(name)
	if err != nil {
		return nil, nil, nil, err
	}
	_, provider, err := m.resolveAdapters(cfg.Agent.Type, cfg.Sandbox.Provider)
	if err != nil {
		return nil, nil, nil, err
	}
	target, err := provider.Attach(ctx, cfg.Sandbox.ContainerName)
	if errors.Is(err, sandbox.ErrNotFound) {
		return nil, nil, nil, fmt.Errorf("sandbox for %s is absent", name)
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("attach sandbox for %s: %w", name, err)
	}
	return target, provider, cfg, nil
}

func (m *Manager) resolveAdapters(agentName, providerName string) (agent.Agent, sandbox.SandboxProvider, error) {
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
