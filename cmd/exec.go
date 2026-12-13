package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"opodmancode/internal/environment"
	"opodmancode/internal/sandbox"
	"opodmancode/internal/terminal"
	"opodmancode/internal/volumes"
)

func addExecutionCommands(root *cobra.Command, factories envFactories) {
	execCmd := &cobra.Command{
		Use:   "exec [NAME] -- COMMAND [ARGS...]",
		Short: "Execute a command in an environment sandbox",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			nameArgs, command := splitExecArgs(cmd, args)
			if len(command) == 0 {
				return errors.New("no command supplied; use `exec [NAME] -- COMMAND [ARGS...]`")
			}
			selection, err := resolveCommandSelection(factories, cmd, nameArgs)
			if err != nil {
				return err
			}
			global, _, manager, err := loadGlobalConfigAndManager(factories)
			if err != nil {
				return err
			}
			target, cfg, err := ensureRunning(manager, cmd, selection)
			if err != nil {
				return err
			}
			agentEnv, err := manager.AgentEnv(cfg.Name)
			if err != nil {
				return fmt.Errorf("agent environment for %q: %w", cfg.Name, err)
			}
			tty, err := ttyFor(cmd, cmd.InOrStdin())
			if err != nil {
				return err
			}
			runErr := target.Exec(cmd.Context(), command, sandbox.ExecOptions{
				WorkingDir: selection.WorkDir,
				Env:        agentEnv,
				TTY:        tty,
				Stdin:      cmd.InOrStdin(),
				Stdout:     cmd.OutOrStdout(),
				Stderr:     cmd.ErrOrStderr(),
			})
			if runErr != nil {
				runErr = fmt.Errorf("exec in environment %q (%s): %w", cfg.Name, cfg.Sandbox.Provider, runErr)
			}
			if global.StopOnExitEnabled() {
				if err := manager.Stop(context.WithoutCancel(cmd.Context()), cfg.Name); err != nil {
					return errors.Join(runErr, fmt.Errorf("stop environment %q after exit: %w", cfg.Name, err))
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "stopped: %s\n", cfg.Name); err != nil {
					return errors.Join(runErr, err)
				}
			}
			return runErr
		},
	}
	execCmd.Flags().Bool("tty", false, "allocate an interactive TTY (auto-detected by default)")

	shellCmd := &cobra.Command{
		Use:   "shell [NAME]",
		Short: "Open an interactive shell in an environment sandbox",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			selection, err := resolveCommandSelection(factories, cmd, args)
			if err != nil {
				return err
			}
			global, _, manager, err := loadGlobalConfigAndManager(factories)
			if err != nil {
				return err
			}
			target, cfg, err := ensureRunning(manager, cmd, selection)
			if err != nil {
				return err
			}
			agentEnv, err := manager.AgentEnv(cfg.Name)
			if err != nil {
				return fmt.Errorf("agent environment for %q: %w", cfg.Name, err)
			}
			tty, err := ttyFor(cmd, cmd.InOrStdin())
			if err != nil {
				return err
			}
			runErr := target.Shell(cmd.Context(), sandbox.ShellOptions{
				WorkingDir: selection.WorkDir,
				Env:        agentEnv,
				TTY:        tty,
				Stdin:      cmd.InOrStdin(),
				Stdout:     cmd.OutOrStdout(),
				Stderr:     cmd.ErrOrStderr(),
			})
			if runErr != nil {
				runErr = fmt.Errorf("shell in environment %q (%s): %w", cfg.Name, cfg.Sandbox.Provider, runErr)
			}
			if global.StopOnExitEnabled() {
				if err := manager.Stop(context.WithoutCancel(cmd.Context()), cfg.Name); err != nil {
					return errors.Join(runErr, fmt.Errorf("stop environment %q after exit: %w", cfg.Name, err))
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "stopped: %s\n", cfg.Name); err != nil {
					return errors.Join(runErr, err)
				}
			}
			return runErr
		},
	}
	shellCmd.Flags().Bool("tty", false, "allocate an interactive TTY (auto-detected by default)")

	root.AddCommand(execCmd, shellCmd)
}

// resolveCommandSelection applies the same directory rules as launch when no
// explicit name is given. An explicit name may be used outside its root; in
// that case the shell opens at /workspace.
func resolveCommandSelection(factories envFactories, cmd *cobra.Command, nameArgs []string) (environment.Selection, error) {
	if len(nameArgs) > 1 {
		return environment.Selection{}, errors.New("expected at most one environment name before `--`")
	}
	targetDir, err := currentDirectory()
	if err != nil {
		return environment.Selection{}, err
	}
	global, _, manager, err := loadGlobalConfigAndManager(factories)
	if err != nil {
		return environment.Selection{}, err
	}
	resolver := &environment.Resolver{Store: manager.Store, ActiveProvider: manager.ActiveProvider}
	override := environmentOverride(cmd)

	if len(nameArgs) == 1 {
		if override != "" && override != nameArgs[0] {
			return environment.Selection{}, fmt.Errorf("--env %q conflicts with explicit environment %q", override, nameArgs[0])
		}
		cfg, err := manager.Get(nameArgs[0])
		if err != nil {
			return environment.Selection{}, fmt.Errorf("environment %q: %w", nameArgs[0], err)
		}
		workDir := volumes.WorkspaceRoot
		if cfg.Covers(targetDir) {
			workDir, err = cfg.WorkDir(targetDir)
			if err != nil {
				return environment.Selection{}, err
			}
		}
		return environment.Selection{Config: cfg, WorkDir: workDir, Source: "argument"}, nil
	}

	selection, err := resolver.Resolve(override, targetDir, global)
	if err != nil {
		if errors.Is(err, environment.ErrNoCandidate) {
			return environment.Selection{}, fmt.Errorf("%w: %s; run `opodmancode %s` to create one or `env use NAME %s` to choose an existing environment", err, targetDir, targetDir, targetDir)
		}
		return environment.Selection{}, err
	}
	return selection, nil
}

func currentDirectory() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve current directory: %w", err)
	}
	return volumes.Resolve(cwd)
}

func ensureRunning(manager *environment.Manager, cmd *cobra.Command, selection environment.Selection) (sandbox.Sandbox, *environment.Config, error) {
	target, cfg, err := manager.EnsureRunning(cmd.Context(), selection.Config.Name)
	if err != nil {
		return nil, nil, fmt.Errorf("environment %q is not ready: %w", selection.Config.Name, err)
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
