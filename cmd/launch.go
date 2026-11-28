package cmd

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"opodmancode/internal/agent"
)

// addLaunchCommand makes the root command accept the documented launch form:
// `opodmancode .`, `opodmancode /path/to/project`, or the same with `--env`.
// The path is used as the agent working directory; host mounts remain an
// explicit authorization concern and are never added here.
func addLaunchCommand(root *cobra.Command, factories envFactories) {
	root.Args = cobra.ArbitraryArgs
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if len(args) > 1 {
			return errors.New("expected at most one launch path; use `exec NAME -- COMMAND` to pass arguments")
		}

		workingDir, err := launchWorkingDir(args[0])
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
		tty, err := ttyFor(cmd, cmd.InOrStdin())
		if err != nil {
			return err
		}
		if err := manager.Launch(cmd.Context(), name, agent.LaunchOptions{
			WorkingDir: workingDir,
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

func launchWorkingDir(value string) (string, error) {
	if value == "." {
		return "/workspace", nil
	}
	if filepath.IsAbs(value) {
		return filepath.ToSlash(value), nil
	}
	return "", fmt.Errorf("launch path %q must be `.` or an absolute path; authorize host directories with `opodmancode volumes add PATH`", value)
}
