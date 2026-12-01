package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"opodmancode/internal/config"
	"opodmancode/internal/image"
	"opodmancode/internal/runtime"
)

func addConfigCommands(root *cobra.Command, factories envFactories) {
	configCmd := &cobra.Command{
		Use:   "config",
		Short: "Show or update global settings and environment defaults",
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
		newDefaultCommand(factories, "provider", "global", []string{"auto", "podman", "docker"}, func(d *config.Defaults, value string) { d.Provider = value }),
		newDefaultCommand(factories, "agent", "environment default", []string{"opencode"}, func(d *config.Defaults, value string) { d.Agent = value }),
		newDefaultCommand(factories, "image", "environment default", image.Supported(), func(d *config.Defaults, value string) { d.Image = value }),
		newDefaultCommand(factories, "network", "environment default", []string{"default", "host"}, func(d *config.Defaults, value string) { d.Network = value }),
		newClipboardCommand(factories),
	)

	root.AddCommand(configCmd)
}

func newDefaultCommand(factories envFactories, name, scope string, allowed []string, set func(*config.Defaults, string)) *cobra.Command {
	return &cobra.Command{
		Use:   name + " VALUE",
		Short: fmt.Sprintf("Set the %s %s", scope, name),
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
		Short: "Set the global clipboard forwarding setting",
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

type configPalette struct {
	enabled bool
	title   string
	label   string
	value   string
	muted   string
	reset   string
}

func newConfigPalette(out io.Writer) configPalette {
	if !colorEnabled(out) {
		return configPalette{}
	}
	return configPalette{
		enabled: true,
		title:   "\x1b[1;36m",
		label:   "\x1b[2m",
		value:   "\x1b[1;32m",
		muted:   "\x1b[2m",
		reset:   "\x1b[0m",
	}
}

func (p configPalette) paint(style, text string) string {
	if !p.enabled || style == "" {
		return text
	}
	return style + text + p.reset
}

func colorEnabled(out io.Writer) bool {
	if _, disabled := os.LookupEnv("NO_COLOR"); disabled {
		return false
	}
	file, ok := out.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func printDefaults(cmd *cobra.Command, factories envFactories, cfg *config.Config) error {
	defaults := cfg.Defaults
	out := cmd.OutOrStdout()
	p := newConfigPalette(out)

	writeSection := func(title string, items [][2]string) error {
		if _, err := fmt.Fprintln(out, p.paint(p.title, title)); err != nil {
			return err
		}
		for _, item := range items {
			line := fmt.Sprintf("  %s %s %s",
				p.paint(p.label, "•"),
				p.paint(p.label, item[0]+":"),
				p.paint(p.value, item[1]),
			)
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
		return nil
	}

	if err := writeSection("Global settings", [][2]string{
		{"provider", defaults.Provider},
		{"clipboard", cfg.Clipboard},
	}); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out); err != nil {
		return err
	}
	if err := writeSection("Environment defaults", [][2]string{
		{"agent", defaults.Agent},
		{"image", defaults.Image},
		{"network", defaults.Network},
	}); err != nil {
		return err
	}

	report := detectRuntime(factories, cmd.Context())
	if diag := report.DiagnosticForInactive(runtime.Name(defaults.Provider)); diag != "" {
		_, err := fmt.Fprintln(cmd.ErrOrStderr(), p.paint(p.muted, "note: "+diag))
		return err
	}
	return nil
}
