package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"opodmancode/internal/agent"
	"opodmancode/internal/environment"
	"opodmancode/internal/volumes"
)

// addLaunchCommand makes the root command the directory launcher:
// `opodmancode .`, `opodmancode /path`, or the same with `--env`/creation flags.
func addLaunchCommand(root *cobra.Command, factories envFactories) {
	var creation creationOptions
	addCreationFlags(root, &creation)

	root.Args = cobra.ArbitraryArgs
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if len(args) > 1 {
			return errors.New("expected at most one launch path; use `exec NAME -- COMMAND` to pass arguments")
		}
		dir, err := resolveTargetDir(args[0])
		if err != nil {
			return err
		}
		global, _, manager, err := loadGlobalConfigAndManager(factories)
		if err != nil {
			return err
		}
		resolver := &environment.Resolver{Store: manager.Store, ActiveProvider: manager.ActiveProvider}
		override := environmentOverride(cmd)
		selection, err := resolver.Resolve(override, dir, global)
		recordSelection := false
		if errors.Is(err, environment.ErrNoCandidate) {
			options, err := creation.resolve(cmd, global.Defaults, cmd.InOrStdin(), cmd.OutOrStdout())
			if err != nil {
				return err
			}
			options.Directory = dir
			cfg, err := manager.Create(cmd.Context(), options)
			if err != nil {
				return err
			}
			selection = environment.Selection{Config: cfg, WorkDir: volumes.WorkspaceRoot, Source: "created for this directory"}
			recordSelection = true
		} else if err != nil {
			return err
		} else if override == "" {
			recordSelection = true
		}

		tty, err := ttyFor(cmd, cmd.InOrStdin())
		if err != nil {
			return err
		}
		launchErr := manager.Launch(cmd.Context(), selection.Config.Name, agent.LaunchOptions{
			WorkingDir: selection.WorkDir,
			TTY:        tty,
			Stdin:      cmd.InOrStdin(),
			Stdout:     cmd.OutOrStdout(),
			Stderr:     cmd.ErrOrStderr(),
		})
		if launchErr != nil {
			launchErr = fmt.Errorf("launch environment %q: %w", selection.Config.Name, launchErr)
		}
		var postErr error
		if recordSelection {
			if err := global.SetDirectoryEnvironment(dir, selection.Config.Name); err != nil {
				postErr = errors.Join(postErr, err)
			} else if err := saveGlobalConfig(factories, global); err != nil {
				postErr = errors.Join(postErr, err)
			}
		}
		if global.StopOnExitEnabled() {
			if err := manager.Stop(context.WithoutCancel(cmd.Context()), selection.Config.Name); err != nil {
				postErr = errors.Join(postErr, fmt.Errorf("stop environment %q after exit: %w", selection.Config.Name, err))
			} else if _, err := fmt.Fprintf(cmd.OutOrStdout(), "stopped: %s\n", selection.Config.Name); err != nil {
				postErr = errors.Join(postErr, err)
			}
		}
		return errors.Join(launchErr, postErr)
	}
}

func resolveTargetDir(value string) (string, error) {
	if value == "" {
		value = "."
	}
	dir, err := volumes.Resolve(value)
	if err != nil {
		return "", fmt.Errorf("resolve directory %q: %w", value, err)
	}
	return dir, nil
}
