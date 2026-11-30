package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"opodmancode/internal/environment"
)

func addWhoamiCommand(root *cobra.Command, factories envFactories) {
	root.AddCommand(&cobra.Command{
		Use:   "whoami [PATH]",
		Short: "Show the environment selected for a directory",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := resolveTargetDir(firstArg(args, "."))
			if err != nil {
				return err
			}
			global, _, manager, err := loadGlobalConfigAndManager(factories)
			if err != nil {
				return err
			}
			resolver := &environment.Resolver{Store: manager.Store, ActiveProvider: manager.ActiveProvider}
			selection, err := resolver.Resolve(environmentOverride(cmd), dir, global)
			if err != nil {
				if errors.Is(err, environment.ErrNoCandidate) {
					return fmt.Errorf("%w: %s; run `opodmancode %s` to create one or `env use NAME %s` to choose an existing environment", err, dir, dir, dir)
				}
				return err
			}

			view, err := manager.Inspect(cmd.Context(), selection.Config.Name)
			if err != nil {
				return fmt.Errorf("inspect selected environment %s: %w", selection.Config.Name, err)
			}
			cfg := selection.Config
			_, err = fmt.Fprintf(cmd.OutOrStdout(),
				"name: %s\nid: %s\nroot directory: %s\nworking directory: %s\nselection: %s\nsandbox status: %s\nagent: %s\nprovider: %s\nimage: %s\nnetwork: %s\n",
				cfg.Name, cfg.ID, cfg.Directory, selection.WorkDir, selection.Source, view.Info.Status,
				cfg.Agent.Type, cfg.Sandbox.Provider, cfg.Sandbox.Image, cfg.Sandbox.Network)
			return err
		},
	})
}
