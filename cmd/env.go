package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"opodmancode/internal/environment"
)

func addEnvCommands(root *cobra.Command, factories envFactories) {
	envCmd := &cobra.Command{
		Use:   "env",
		Short: "Manage persistent directory environments",
	}

	var createOptions creationOptions
	createCmd := &cobra.Command{
		Use:   "create [PATH]",
		Short: "Create an environment for a directory and its persistent sandbox",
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
			options, err := createOptions.resolve(cmd, global.Defaults, cmd.InOrStdin(), cmd.OutOrStdout())
			if err != nil {
				return err
			}
			options.Directory = dir
			cfg, err := manager.Create(cmd.Context(), options)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "created %s (id: %s, directory: %s, image: %s)\n",
				cfg.Name, cfg.ID, cfg.Directory, cfg.Sandbox.Image)
			return err
		},
	}
	addCreationFlags(createCmd, &createOptions)
	envCmd.AddCommand(createCmd)

	envCmd.AddCommand(&cobra.Command{
		Use:     "ls [PATH]",
		Aliases: []string{"list"},
		Short:   "List active-provider environments or those covering a directory",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			global, _, manager, err := loadGlobalConfigAndManager(factories)
			if err != nil {
				return err
			}
			var views []environment.View
			dir := ""
			selectionDir := ""
			if len(args) == 1 {
				dir, err = resolveTargetDir(args[0])
				if err != nil {
					return err
				}
				selectionDir = dir
				views, err = manager.ListForDirectory(cmd.Context(), dir)
			} else {
				views, err = manager.List(cmd.Context())
				if err == nil {
					if cwd, cwdErr := currentDirectory(); cwdErr == nil {
						selectionDir = cwd
					}
				}
			}
			if err != nil {
				return err
			}
			selected := ""
			var selectionErr error
			var ambiguous *environment.AmbiguousError
			if selectionDir != "" {
				resolver := &environment.Resolver{Store: manager.Store, ActiveProvider: manager.ActiveProvider}
				selection, err := resolver.Resolve(environmentOverride(cmd), selectionDir, global)
				switch {
				case err == nil:
					selected = selection.Config.Name
				case errors.As(err, &ambiguous):
					// Listing remains useful; no environment is current until use.
				case errors.Is(err, environment.ErrNoCandidate):
					// The directory is simply not covered by any environment.
				default:
					selectionErr = err
				}
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(writer, "NAME\tDIRECTORY\tWORKDIR\tAGENT\tPROVIDER\tIMAGE\tNETWORK\tSTATUS\tIN USE"); err != nil {
				return err
			}
			for _, view := range views {
				cfg := view.Config
				workDir, err := cfg.WorkDir(cfg.Directory)
				if err != nil {
					return err
				}
				if dir != "" {
					workDir, err = cfg.WorkDir(dir)
					if err != nil {
						return err
					}
				}
				marker := ""
				if cfg.Name == selected {
					marker = "current"
				}
				if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					cfg.Name, cfg.Directory, workDir, cfg.Agent.Type, cfg.Sandbox.Provider,
					cfg.Sandbox.Image, cfg.Sandbox.Network, view.Info.Status, marker); err != nil {
					return err
				}
			}
			if err := writer.Flush(); err != nil {
				return err
			}
			if ambiguous != nil {
				if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "no current environment: %v\n", ambiguous); err != nil {
					return err
				}
			}
			return selectionErr
		},
	})

	envCmd.AddCommand(&cobra.Command{
		Use:   "use NAME [PATH]",
		Short: "Set the environment used by a directory without touching sandboxes",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := resolveTargetDir(firstArg(args[1:], "."))
			if err != nil {
				return err
			}
			global, _, manager, err := loadGlobalConfigAndManager(factories)
			if err != nil {
				return err
			}
			cfg, err := manager.Get(args[0])
			if err != nil {
				return fmt.Errorf("environment %q: %w", args[0], err)
			}
			if !cfg.Covers(dir) {
				return fmt.Errorf("environment %q is rooted at %s and does not cover %s", cfg.Name, cfg.Directory, dir)
			}
			if err := global.SetDirectoryEnvironment(dir, cfg.Name); err != nil {
				return err
			}
			if err := saveGlobalConfig(factories, global); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "directory %s now uses %s\n", dir, cfg.Name)
			return err
		},
	})

	envCmd.AddCommand(&cobra.Command{
		Use:   "inspect NAME",
		Short: "Inspect an environment and its sandbox",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			view, err := manager.Inspect(cmd.Context(), args[0])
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

	envCmd.AddCommand(newLifecycleCommand(factories, "start", "Start an environment sandbox", func(m *environment.Manager, ctx context.Context, name string) error {
		return m.Start(ctx, name)
	}))
	envCmd.AddCommand(newLifecycleCommand(factories, "stop", "Stop an environment sandbox", func(m *environment.Manager, ctx context.Context, name string) error {
		return m.Stop(ctx, name)
	}))
	envCmd.AddCommand(newLifecycleCommand(factories, "restart", "Restart an environment sandbox", func(m *environment.Manager, ctx context.Context, name string) error {
		return m.Restart(ctx, name)
	}))

	var force bool
	removeCmd := &cobra.Command{
		Use:     "rm NAME...",
		Aliases: []string{"remove"},
		Short:   "Remove one or more environments' managed containers and configs only",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := confirmRemoval(cmd, args, force); err != nil {
				return err
			}
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			global, exists, err := loadGlobalConfig(factories, cmd.Context())
			if err != nil {
				return err
			}
			var errs []error
			removed := 0
			for _, name := range args {
				if err := manager.Remove(cmd.Context(), name); err != nil {
					if len(args) == 1 {
						return err
					}
					errs = append(errs, fmt.Errorf("%s: %w", name, err))
					continue
				}
				if exists {
					global.ClearEnvironmentReferences(name)
				}
				removed++
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "removed %s (host files untouched)\n", name); err != nil {
					return err
				}
			}
			if exists && removed > 0 {
				if err := saveGlobalConfig(factories, global); err != nil {
					return err
				}
			}
			if len(errs) == 1 {
				return fmt.Errorf("remove environment: %w", errs[0])
			}
			if len(errs) > 1 {
				return fmt.Errorf("remove environments: %w", errors.Join(errs...))
			}
			return nil
		},
	}
	removeCmd.Flags().BoolVar(&force, "force", false, "skip the interactive 'yes' confirmation")
	envCmd.AddCommand(removeCmd)

	root.AddCommand(envCmd)
}

// confirmRemoval asks the user to type 'yes' before discarding container-local
// state. --force is the non-interactive escape hatch for scripts.
func confirmRemoval(cmd *cobra.Command, names []string, force bool) error {
	if force {
		return nil
	}
	prompt := fmt.Sprintf("Remove %s and its container-local state? Type 'yes' to confirm: ", names[0])
	if len(names) > 1 {
		prompt = fmt.Sprintf("Remove %d environments and their container-local state (%s)? Type 'yes' to confirm: ", len(names), strings.Join(names, ", "))
	}
	if _, err := fmt.Fprint(cmd.OutOrStdout(), prompt); err != nil {
		return err
	}
	answer, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read removal confirmation: %w", err)
	}
	if strings.TrimSpace(answer) != "yes" {
		if len(names) == 1 {
			return fmt.Errorf("removal of %s was not confirmed; rerun with --force for non-interactive use", names[0])
		}
		return fmt.Errorf("removal of %d environments was not confirmed; rerun with --force for non-interactive use", len(names))
	}
	return nil
}

func newLifecycleCommand(factories envFactories, use, short string, run func(*environment.Manager, context.Context, string) error) *cobra.Command {
	return &cobra.Command{
		Use:   use + " NAME",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			if err := run(manager, cmd.Context(), args[0]); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", use, args[0])
			return err
		},
	}
}

func firstArg(args []string, fallback string) string {
	if len(args) == 0 {
		return fallback
	}
	return args[0]
}
