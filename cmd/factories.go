package cmd

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"opodmancode/internal/agent"
	"opodmancode/internal/agent/opencode"
	"opodmancode/internal/config"
	"opodmancode/internal/environment"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/sandbox/podman"
)

type envFactories struct {
	manager    func() (*environment.Manager, error)
	configPath func() (string, error)
}

func newEnvFactories() envFactories {
	return envFactories{
		configPath: config.DefaultPath,
		manager: func() (*environment.Manager, error) {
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
			return &environment.Manager{
				Store:     environment.Store{Dir: filepath.Join(dir, "environments")},
				Agents:    agents,
				Providers: providers,
			}, nil
		},
	}
}

func newAgentRegistry() (*registry.Registry[agent.Agent], error) {
	agents := registry.New[agent.Agent]()
	if err := agents.Register("opencode", opencode.New()); err != nil {
		return nil, fmt.Errorf("register agent: %w", err)
	}
	return agents, nil
}

func newProviderRegistry() (*registry.Registry[sandbox.SandboxProvider], error) {
	providers := registry.New[sandbox.SandboxProvider]()
	if err := providers.Register("podman", podman.New()); err != nil {
		return nil, fmt.Errorf("register provider: %w", err)
	}
	return providers, nil
}

func loadGlobalConfig(factories envFactories) (*config.Config, bool, error) {
	if factories.configPath == nil {
		return nil, false, errors.New("config path is not configured")
	}
	path, err := factories.configPath()
	if err != nil {
		return nil, false, fmt.Errorf("resolve config path: %w", err)
	}
	cfg, err := config.Load(path)
	if errors.Is(err, config.ErrNotInitialized) {
		return config.New(), false, nil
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

func environmentOverride(cmd *cobra.Command) string {
	override, err := cmd.Root().PersistentFlags().GetString("env")
	if err != nil {
		return ""
	}
	return override
}

func resolverFor(factories envFactories) (*environment.Resolver, error) {
	manager, err := factories.manager()
	if err != nil {
		return nil, err
	}
	store := manager.Store
	return &environment.Resolver{Store: store}, nil
}
