package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"opodmancode/internal/agent"
	"opodmancode/internal/agent/opencode"
	"opodmancode/internal/config"
	"opodmancode/internal/registry"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/sandbox/podman"
	"opodmancode/internal/setup"
)

type appFactories struct {
	agents    func() (*registry.Registry[agent.Agent], error)
	providers func() (*registry.Registry[sandbox.SandboxProvider], error)
	path      func() (string, error)
}

func newAppFactories() appFactories {
	return appFactories{
		agents:    newAgentRegistry,
		providers: newProviderRegistry,
		path:      config.DefaultPath,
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

func newSetupRunner(factories appFactories) (*setup.Runner, error) {
	agents, err := factories.agents()
	if err != nil {
		return nil, err
	}
	providers, err := factories.providers()
	if err != nil {
		return nil, err
	}
	runner := &setup.Runner{
		Agents:         agents,
		Providers:      providers,
		ConfigPathFunc: factories.path,
		Detect:         setupRuntimeDetect,
	}
	return runner, nil
}

func addSetupCommands(root *cobra.Command, factories appFactories) {
	root.AddCommand(&cobra.Command{
		Use:   "init",
		Short: "Run first-time setup",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			runner, err := newSetupRunner(factories)
			if err != nil {
				return err
			}
			if _, err := runner.Run(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout()); err != nil {
				return err
			}
			return nil
		},
	})

	var force bool
	setupCmd := &cobra.Command{
		Use:   "setup",
		Short: "Configure supported agents, runtime, and base image",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			runner, err := newSetupRunner(factories)
			if err != nil {
				return err
			}
			if !force {
				if err := setup.EnsureConfig(cmd.Context(), runner, cmd.InOrStdin(), cmd.OutOrStdout()); err != nil {
					return err
				}
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "Setup already complete. Use --force to run again.")
				return err
			}
			if _, err := runner.Run(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout()); err != nil {
				return err
			}
			return nil
		},
	}
	setupCmd.Flags().BoolVar(&force, "force", false, "run setup even when global config exists")
	root.AddCommand(setupCmd)
}

func ensureConfigForRun(ctx context.Context, factories appFactories) error {
	runner, err := newSetupRunner(factories)
	if err != nil {
		return err
	}
	return setup.EnsureConfig(ctx, runner, os.Stdin, os.Stdout)
}
