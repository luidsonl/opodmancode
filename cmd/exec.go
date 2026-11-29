package cmd

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"opodmancode/internal/environment"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/terminal"
)

func addExecutionCommands(root *cobra.Command, factories envFactories) {
	execCmd := &cobra.Command{
		Use:   "exec [NAME] -- COMMAND [ARGS...]",
		Short: "Execute a command in an environment sandbox",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			nameArgs, command := splitExecArgs(cmd, args)
			if len(command) == 0 {
				return errors.New("no command supplied; use `exec NAME -- COMMAND [ARGS...]`")
			}
			name, err := resolveEnvironmentName(factories, cmd, nameArgs)
			if err != nil {
				return activeEnvironmentError(err)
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
			if err := target.Exec(cmd.Context(), command, sandbox.ExecOptions{
				WorkingDir: "/workspace",
				Env:        agentEnv,
				TTY:        tty,
				Stdin:      cmd.InOrStdin(),
				Stdout:     cmd.OutOrStdout(),
				Stderr:     cmd.ErrOrStderr(),
			}); err != nil {
				return fmt.Errorf("exec in environment %q (%s): %w", cfg.Name, cfg.Sandbox.Provider, err)
			}
			return nil
		},
	}
	execCmd.Flags().Bool("tty", false, "allocate an interactive TTY (auto-detected by default)")

	shellCmd := &cobra.Command{
		Use:   "shell [NAME]",
		Short: "Open an interactive shell in an environment sandbox",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := resolveEnvironmentName(factories, cmd, args)
			if err != nil {
				return activeEnvironmentError(err)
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
				return fmt.Errorf("shell in environment %q (%s): %w", cfg.Name, cfg.Sandbox.Provider, err)
			}
			return nil
		},
	}
	shellCmd.Flags().Bool("tty", false, "allocate an interactive TTY (auto-detected by default)")

	root.AddCommand(execCmd, shellCmd)
}

func agentEnvironment(factories envFactories, cmd *cobra.Command, name string) ([]string, error) {
	manager, err := factories.manager()
	if err != nil {
		return nil, err
	}
	values, err := manager.AgentEnv(name)
	if err != nil {
		return nil, fmt.Errorf("agent environment for environment %q: %w", name, err)
	}
	return values, nil
}

func ensureRunning(factories envFactories, cmd *cobra.Command, name string) (sandbox.Sandbox, *environment.Config, error) {
	manager, err := factories.manager()
	if err != nil {
		return nil, nil, err
	}
	target, cfg, err := manager.EnsureRunning(cmd.Context(), name)
	if err != nil {
		return nil, nil, fmt.Errorf("environment %q is not ready: %w", name, err)
	}
	return target, cfg, nil
}

func splitExecArgs(cmd *cobra.Command, args []string) ([]string, []string) {
	dash := cmd.ArgsLenAtDash()
	if dash < 0 {
		return nil, args
	}
	if dash > len(args) {
		return args, nil
	}
	return args[:dash], args[dash:]
}

func ttyFor(cmd *cobra.Command, input io.Reader) (bool, error) {
	if cmd.Flags().Changed("tty") {
		return cmd.Flags().GetBool("tty")
	}
	return terminal.IsTerminal(input), nil
}
