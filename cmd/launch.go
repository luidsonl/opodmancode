package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"opodmancode/internal/agent"
	"opodmancode/internal/volumes"
)

// addLaunchCommand makes the root command accept the documented launch form:
// `opodmancode .`, `opodmancode /path/to/project`, or the same with `--env`.
// The directory must already be authorized for the selected environment; a
// launch never adds a bind mount implicitly.
func addLaunchCommand(root *cobra.Command, factories envFactories) {
	root.Args = cobra.ArbitraryArgs
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if len(args) > 1 {
			return errors.New("expected at most one launch path; use `exec NAME -- COMMAND` to pass arguments")
		}

		hostPath, err := launchHostPath(args[0])
		if err != nil {
			return err
		}
		name, err := resolveEnvironmentName(factories, cmd, nil)
		if err != nil {
			return activeEnvironmentError(err)
		}
		manager, err := factories.manager()
		if err != nil {
			return err
		}
		mount, err := manager.ResolveMount(name, hostPath)
		if err != nil {
			return launchAuthorizationError(err, hostPath, cmd)
		}
		tty, err := ttyFor(cmd, cmd.InOrStdin())
		if err != nil {
			return err
		}
		if err := manager.Launch(cmd.Context(), name, agent.LaunchOptions{
			WorkingDir: mount.Target,
			TTY:        tty,
			Stdin:      cmd.InOrStdin(),
			Stdout:     cmd.OutOrStdout(),
			Stderr:     cmd.ErrOrStderr(),
		}); err != nil {
			return fmt.Errorf("launch environment %q: %w", name, err)
		}
		return nil
	}
}

func launchHostPath(value string) (string, error) {
	if value == "." {
		current, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve current directory: %w", err)
		}
		return current, nil
	}
	if !filepath.IsAbs(value) {
		return "", fmt.Errorf("launch path %q must be `.` or an absolute path; authorize host directories with `opodmancode volumes add PATH`", value)
	}
	return value, nil
}

func launchAuthorizationError(err error, hostPath string, cmd *cobra.Command) error {
	if !errors.Is(err, volumes.ErrUnauthorized) {
		return fmt.Errorf("resolve launch directory %q: %w", hostPath, err)
	}
	override, _ := cmd.Root().PersistentFlags().GetString("env")
	scope := ""
	if override != "" {
		scope = " --env " + override
	}
	return fmt.Errorf("directory %q is not authorized; run `opodmancode volumes add %q%s` first: %w", hostPath, hostPath, scope, err)
}
