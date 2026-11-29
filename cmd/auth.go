package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"opodmancode/internal/sandbox"
)

// addAuthCommand implements ADR-0003: print adapter-owned, in-sandbox login
// guidance and hand off to an interactive shell. Host credentials are never
// read, copied, mounted, prompted for, or injected into the sandbox.
func addAuthCommand(root *cobra.Command, factories envFactories) {
	cmd := &cobra.Command{
		Use:   "auth [NAME]",
		Short: "Configure agent authentication inside an environment",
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
			instructions, err := manager.AuthInstructions(name)
			if err != nil {
				return err
			}
			for _, line := range instructions {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), line); err != nil {
					return err
				}
			}

			target, cfg, err := ensureRunning(factories, cmd, name)
			if err != nil {
				return err
			}
			tty, err := ttyFor(cmd, cmd.InOrStdin())
			if err != nil {
				return err
			}
			agentEnv, err := agentEnvironment(factories, cmd, name)
			if err != nil {
				return err
			}
			if err := target.Shell(cmd.Context(), sandbox.ShellOptions{
				WorkingDir: "/workspace",
				Env:        agentEnv,
				TTY:        tty,
				Stdin:      cmd.InOrStdin(),
				Stdout:     cmd.OutOrStdout(),
				Stderr:     cmd.ErrOrStderr(),
			}); err != nil {
				return fmt.Errorf("auth shell in environment %q (%s): %w", cfg.Name, cfg.Sandbox.Provider, err)
			}
			return nil
		},
	}
	cmd.Flags().Bool("tty", false, "allocate an interactive TTY (auto-detected by default)")
	root.AddCommand(cmd)
}
