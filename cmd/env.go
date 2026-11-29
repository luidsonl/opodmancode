package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"opodmancode/internal/config"
	"opodmancode/internal/environment"
	"opodmancode/internal/image"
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

func addEnvCommands(root *cobra.Command, factories envFactories) {
	envCmd := &cobra.Command{
		Use:   "env",
		Short: "Manage persistent environments",
	}

	var agentName, providerName, imageName string
	createCmd := &cobra.Command{
		Use:   "create NAME",
		Short: "Create an environment and its persistent sandbox",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			cfg, err := manager.Create(cmd.Context(), args[0], agentName, providerName, imageName)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "created %s (id: %s, image: %s)\n", cfg.Name, cfg.ID, cfg.Sandbox.Image)
			return err
		},
	}
	createCmd.Flags().StringVar(&agentName, "agent", "opencode", "agent identifier")
	createCmd.Flags().StringVar(&providerName, "provider", "podman", "sandbox provider identifier")
	createCmd.Flags().StringVar(&imageName, "image", image.Default(), "supported base image identifier")

	envCmd.AddCommand(createCmd)
	envCmd.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: "List environments",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			views, err := manager.List(cmd.Context())
			if err != nil {
				return err
			}
			active := activeMarker(factories)
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(writer, "NAME\tID\tAGENT\tPROVIDER\tIMAGE\tSTATUS"); err != nil {
				return err
			}
			for _, view := range views {
				marker := ""
				if view.Config.Name == active {
					marker = " (active)"
				}
				if _, err := fmt.Fprintf(writer, "%s%s\t%s\t%s\t%s\t%s\t%s\n",
					view.Config.Name,
					marker,
					view.Config.ID,
					view.Config.Agent.Type,
					view.Config.Sandbox.Provider,
					view.Config.Sandbox.Image,
					view.Info.Status,
				); err != nil {
					return err
				}
			}
			return writer.Flush()
		},
	})

	envCmd.AddCommand(newLifecycleCommand(factories, "start", "Start an environment sandbox", func(m *environment.Manager, ctx context.Context, name string) error {
		return m.Start(ctx, name)
	}))
	envCmd.AddCommand(newLifecycleCommand(factories, "stop", "Stop an environment sandbox", func(m *environment.Manager, ctx context.Context, name string) error {
		return m.Stop(ctx, name)
	}))
	envCmd.AddCommand(newLifecycleCommand(factories, "restart", "Restart an environment sandbox", func(m *environment.Manager, ctx context.Context, name string) error {
		return m.Restart(ctx, name)
	}))

	var recreateImage string
	var recreateYes bool
	recreateCmd := &cobra.Command{
		Use:   "recreate [NAME]",
		Short: "Recreate the sandbox with current immutable settings",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := resolveEnvironmentName(factories, cmd, args)
			if err != nil {
				return activeEnvironmentError(err)
			}
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			plan, err := manager.Recreate(cmd.Context(), name, recreateImage, recreateYes)
			if err != nil {
				return err
			}
			if !recreateYes {
				if _, err := fmt.Fprint(cmd.OutOrStdout(), plan.Summary()); err != nil {
					return err
				}
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "rerun with --yes to confirm recreation and writable-layer loss")
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "recreated %s\n", name)
			return err
		},
	}
	recreateCmd.Flags().StringVar(&recreateImage, "image", "", "supported base image for the recreated sandbox")
	recreateCmd.Flags().BoolVar(&recreateYes, "yes", false, "confirm recreation and writable-layer loss")
	envCmd.AddCommand(recreateCmd)

	envCmd.AddCommand(&cobra.Command{
		Use:   "inspect [NAME]",
		Short: "Inspect an environment and its sandbox",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := resolveEnvironmentName(factories, cmd, args)
			if err != nil {
				return activeEnvironmentError(err)
			}
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			view, err := manager.Inspect(cmd.Context(), name)
			if err != nil {
				return err
			}
			data, err := json.MarshalIndent(view.Config, "", "  ")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "sandbox_status: %s\nsandbox_id: %s\n%s\n",
				view.Info.Status, view.Info.ID, data)
			return err
		},
	})

	var force, clearActive bool
	var replacement string
	removeCmd := &cobra.Command{
		Use:   "rm [NAME]",
		Short: "Remove an environment and its managed sandbox",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := resolveEnvironmentName(factories, cmd, args)
			if err != nil {
				return activeEnvironmentError(err)
			}
			if !force {
				return fmt.Errorf("removing %s destroys its sandbox state; rerun with --force to confirm", name)
			}

			globalCfg, active, err := planActiveReplacement(factories, name, clearActive, replacement)
			if err != nil {
				return err
			}

			manager, err := factories.manager()
			if err != nil {
				return err
			}
			if err := manager.Remove(cmd.Context(), name); err != nil {
				return err
			}
			if globalCfg != nil && active == name {
				if err := saveGlobalConfig(factories, globalCfg); err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", name)
			return err
		},
	}
	removeCmd.Flags().BoolVar(&force, "force", false, "confirm removal of persistent sandbox state")
	removeCmd.Flags().BoolVar(&clearActive, "clear-active", false, "clear the global selection when removing the active environment")
	removeCmd.Flags().StringVar(&replacement, "use", "", "select another existing environment after removal")
	envCmd.AddCommand(removeCmd)

	addActiveEnvCommands(root, factories, envCmd)

	root.AddCommand(envCmd)
}

func newLifecycleCommand(factories envFactories, use, short string, run func(*environment.Manager, context.Context, string) error) *cobra.Command {
	return &cobra.Command{
		Use:   use + " [NAME]",
		Short: short,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := resolveEnvironmentName(factories, cmd, args)
			if err != nil {
				return activeEnvironmentError(err)
			}
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			if err := run(manager, cmd.Context(), name); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", use, name)
			return err
		},
	}
}
