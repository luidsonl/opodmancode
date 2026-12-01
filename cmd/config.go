package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"opodmancode/internal/config"
	"opodmancode/internal/image"
	"opodmancode/internal/runtime"
)

func addConfigCommands(root *cobra.Command, factories envFactories) {
	configCmd := &cobra.Command{
		Use:   "config",
		Short: "Show or update global settings and creation defaults",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, _, err := loadGlobalConfig(factories, cmd.Context())
			if err != nil {
				return err
			}
			return printDefaults(cmd, factories, cfg)
		},
	}

	configCmd.AddCommand(
		newDefaultCommand(factories, "provider", []string{"auto", "podman", "docker"}, func(d *config.Defaults, value string) { d.Provider = value }),
		newDefaultCommand(factories, "agent", []string{"opencode"}, func(d *config.Defaults, value string) { d.Agent = value }),
		newDefaultCommand(factories, "image", image.Supported(), func(d *config.Defaults, value string) { d.Image = value }),
		newDefaultCommand(factories, "network", []string{"default", "host"}, func(d *config.Defaults, value string) { d.Network = value }),
		newClipboardCommand(factories),
	)

	root.AddCommand(configCmd)
}

func newDefaultCommand(factories envFactories, name string, allowed []string, set func(*config.Defaults, string)) *cobra.Command {
	return &cobra.Command{
		Use:   name + " VALUE",
		Short: fmt.Sprintf("Set the global %s default", name),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateChoice(name, args[0], allowed); err != nil {
				return err
			}
			cfg, _, err := loadGlobalConfig(factories, cmd.Context())
			if err != nil {
				return err
			}
			next := cfg.Defaults
			set(&next, args[0])
			if name == "provider" {
				report := detectRuntime(factories, cmd.Context())
				if next.Provider == "auto" {
					resolved, err := report.ResolveAuto()
					if err != nil {
						return err
					}
					next.Provider = string(resolved)
				}
				if err := report.ErrorForActive(runtime.Name(next.Provider)); err != nil {
					return err
				}
				providerRegistry, err := providersFromFactories(factories)
				if err != nil {
					return err
				}
				p, err := providerRegistry.Resolve(next.Provider)
				if err != nil {
					return err
				}
				if err := p.CheckAvailability(cmd.Context()); err != nil {
					return err
				}
			}
			if err := cfg.SetDefaults(next); err != nil {
				return err
			}
			if err := saveGlobalConfig(factories, cfg); err != nil {
				return err
			}
			return printDefaults(cmd, factories, cfg)
		},
	}
}

func newClipboardCommand(factories envFactories) *cobra.Command {
	allowed := []string{config.ClipboardOn, config.ClipboardOff}
	return &cobra.Command{
		Use:   "clipboard on|off",
		Short: "Enable or disable host clipboard forwarding",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateChoice("clipboard setting", args[0], allowed); err != nil {
				return err
			}
			cfg, _, err := loadGlobalConfig(factories, cmd.Context())
			if err != nil {
				return err
			}
			if err := cfg.SetClipboard(args[0]); err != nil {
				return err
			}
			if err := saveGlobalConfig(factories, cfg); err != nil {
				return err
			}
			return printDefaults(cmd, factories, cfg)
		},
	}
}

func printDefaults(cmd *cobra.Command, factories envFactories, cfg *config.Config) error {
	defaults := cfg.Defaults
	_, err := fmt.Fprintf(cmd.OutOrStdout(),
		"provider: %s\nagent: %s\nimage: %s\nnetwork: %s\nclipboard: %s\n",
		defaults.Provider, defaults.Agent, defaults.Image, defaults.Network, cfg.Clipboard)
	if err != nil {
		return err
	}
	report := detectRuntime(factories, cmd.Context())
	if diag := report.DiagnosticForInactive(runtime.Name(defaults.Provider)); diag != "" {
		_, err = fmt.Fprintln(cmd.ErrOrStderr(), "note:", diag)
	}
	return err
}
