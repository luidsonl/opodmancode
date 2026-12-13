package cmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"opodmancode/internal/agent"
	"opodmancode/internal/agent/claudecode"
	"opodmancode/internal/agent/opencode"
	"opodmancode/internal/clipboard"
	"opodmancode/internal/config"
	"opodmancode/internal/environment"
	"opodmancode/internal/registry"
	"opodmancode/internal/runtime"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/sandbox/docker"
	"opodmancode/internal/sandbox/podman"
)

type envFactories struct {
	manager      func() (*environment.Manager, error)
	configPath   func() (string, error)
	runtimeProbe func(context.Context) runtime.Report
	providers    func() (*registry.Registry[sandbox.SandboxProvider], error)
}

func newEnvFactories() envFactories {
	factories := envFactories{
		configPath:   config.DefaultPath,
		runtimeProbe: runtime.Detect,
		providers:    newProviderRegistry,
	}
	factories.manager = func() (*environment.Manager, error) {
		return buildManager(factories)
	}
	return factories
}

func buildManager(factories envFactories) (*environment.Manager, error) {
	agents, err := newAgentRegistry()
	if err != nil {
		return nil, err
	}
	providers, err := newProviderRegistry()
	if err != nil {
		return nil, err
	}
	dir, err := config.DefaultDir()
	if err != nil {
		return nil, err
	}
	global, _, err := loadGlobalConfig(factories, context.Background())
	if err != nil {
		return nil, err
	}
	manager := &environment.Manager{
		Store:          environment.Store{Dir: filepath.Join(dir, "environments")},
		Agents:         agents,
		Providers:      providers,
		ActiveProvider: global.Defaults.Provider,
		Git: environment.GitConfig{
			UserName:  global.Git.UserName,
			UserEmail: global.Git.UserEmail,
		},
	}
	if global.ClipboardEnabled() {
		manager.Clipboard = clipboard.New()
	}
	return manager, nil
}

func newAgentRegistry() (*registry.Registry[agent.Agent], error) {
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", opencode.New()); err != nil {
		return nil, fmt.Errorf("register agent: %w", err)
	}
	if err := agents.Register("claude-code", claudecode.New()); err != nil {
		return nil, fmt.Errorf("register agent: %w", err)
	}
	return agents, nil
}

func newProviderRegistry() (*registry.Registry[sandbox.SandboxProvider], error) {
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", podman.New()); err != nil {
		return nil, fmt.Errorf("register provider: %w", err)
	}
	if err := providers.Register("docker", docker.New()); err != nil {
		return nil, fmt.Errorf("register provider: %w", err)
	}
	return providers, nil
}

func loadGlobalConfig(factories envFactories, ctx context.Context) (*config.Config, bool, error) {
	if factories.configPath == nil {
		return nil, false, errors.New("config path is not configured")
	}
	path, err := factories.configPath()
	if err != nil {
		return nil, false, fmt.Errorf("resolve config path: %w", err)
	}
	cfg, err := config.Load(path)
	if errors.Is(err, config.ErrNotInitialized) {
		cfg = config.New()
		report := detectRuntime(factories, ctx)
		resolved, resolveErr := report.ResolveAuto()
		if resolveErr != nil {
			return nil, false, resolveErr
		}
		cfg.Defaults.Provider = string(resolved)
		if saveErr := saveGlobalConfig(factories, cfg); saveErr != nil {
			return nil, false, saveErr
		}
		return cfg, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	return cfg, true, nil
}

func saveGlobalConfig(factories envFactories, cfg *config.Config) error {
	if factories.configPath == nil {
		return errors.New("config path is not configured")
	}
	path, err := factories.configPath()
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	return config.Save(path, cfg)
}

// loadGlobalConfigAndManager uses one config snapshot for command logic and
// manager enforcement. Without this, a provider switch between the two loads
// could let selection and lifecycle checks disagree about the active provider.
func loadGlobalConfigAndManager(factories envFactories) (*config.Config, bool, *environment.Manager, error) {
	cfg, exists, err := loadGlobalConfig(factories, context.Background())
	if err != nil {
		return nil, false, nil, err
	}
	manager, err := factories.manager()
	if err != nil {
		return nil, false, nil, err
	}
	manager.ActiveProvider = cfg.Defaults.Provider
	return cfg, exists, manager, nil
}

func environmentOverride(cmd *cobra.Command) string {
	override, err := cmd.Root().PersistentFlags().GetString("env")
	if err != nil {
		return ""
	}
	return override
}

func detectRuntime(factories envFactories, ctx context.Context) runtime.Report {
	if factories.runtimeProbe != nil {
		return factories.runtimeProbe(ctx)
	}
	return runtime.Detect(ctx)
}

func providersFromFactories(factories envFactories) (*registry.Registry[sandbox.SandboxProvider], error) {
	if factories.providers != nil {
		return factories.providers()
	}
	return newProviderRegistry()
}
