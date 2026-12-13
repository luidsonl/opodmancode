package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"opodmancode/internal/config"
	"opodmancode/internal/image"
	"opodmancode/internal/runtime"
	"opodmancode/internal/terminal"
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
		newConfigEditCommand(factories),
		newDefaultCommand(factories, "provider", "global", []string{"auto", "podman", "docker"}, func(d *config.Defaults, value string) { d.Provider = value }),
		newDefaultCommand(factories, "agent", "environment default", []string{"opencode", "claude-code"}, func(d *config.Defaults, value string) { d.Agent = value }),
		newDefaultCommand(factories, "image", "environment default", image.Supported(), func(d *config.Defaults, value string) { d.Image = value }),
		newDefaultCommand(factories, "network", "environment default", []string{"default", "host"}, func(d *config.Defaults, value string) { d.Network = value }),
		newClipboardCommand(factories),
		newStopOnExitCommand(factories),
		newGitCommand(factories, "git.user.name", "Set the global git user.name for sandbox environments", func(g *config.GitConfig, value string) { g.UserName = value }),
		newGitCommand(factories, "git.user.email", "Set the global git user.email for sandbox environments", func(g *config.GitConfig, value string) { g.UserEmail = value }),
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
				resolved, err := applyProviderSetting(cmd, factories, next.Provider)
				if err != nil {
					return err
				}
				next.Provider = resolved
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

func newGitCommand(factories envFactories, name, short string, set func(*config.GitConfig, string)) *cobra.Command {
	return &cobra.Command{
		Use:   name + " VALUE",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := loadGlobalConfig(factories, cmd.Context())
			if err != nil {
				return err
			}
			next := cfg.Git
			set(&next, args[0])
			if err := cfg.SetGit(next); err != nil {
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

func newStopOnExitCommand(factories envFactories) *cobra.Command {
	allowed := []string{"on", "off"}
	return &cobra.Command{
		Use:   "stop-on-exit on|off",
		Short: "Set the global stop-on-exit setting",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateChoice("stop-on-exit setting", args[0], allowed); err != nil {
				return err
			}
			cfg, _, err := loadGlobalConfig(factories, cmd.Context())
			if err != nil {
				return err
			}
			if err := cfg.SetStopOnExit(args[0]); err != nil {
				return err
			}
			if err := saveGlobalConfig(factories, cfg); err != nil {
				return err
			}
			return printDefaults(cmd, factories, cfg)
		},
	}
}

func applyProviderSetting(cmd *cobra.Command, factories envFactories, value string) (string, error) {
	report := detectRuntime(factories, cmd.Context())
	if value == "auto" {
		resolved, err := report.ResolveAuto()
		if err != nil {
			return "", err
		}
		value = string(resolved)
	}
	if err := report.ErrorForActive(runtime.Name(value)); err != nil {
		return "", err
	}
	providerRegistry, err := providersFromFactories(factories)
	if err != nil {
		return "", err
	}
	p, err := providerRegistry.Resolve(value)
	if err != nil {
		return "", err
	}
	if err := p.CheckAvailability(cmd.Context()); err != nil {
		return "", err
	}
	return value, nil
}

type configMenuItem struct {
	key      string
	scope    string
	options  []string
	freeform bool
}

var configIsTerminal = terminal.IsTerminal

func newConfigEditCommand(factories envFactories) *cobra.Command {
	return &cobra.Command{
		Use:   "edit",
		Short: "Interactively edit global settings and environment defaults",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !configIsTerminal(cmd.InOrStdin()) {
				return fmt.Errorf("config edit requires an interactive terminal; use `opodmancode config <key> <value>`")
			}
			return runConfigEditor(cmd, factories)
		},
	}
}

func runConfigEditor(cmd *cobra.Command, factories envFactories) error {
	items := []configMenuItem{
		{key: "provider", scope: "global", options: []string{"auto", "podman", "docker"}},
		{key: "clipboard", scope: "global", options: []string{config.ClipboardOn, config.ClipboardOff}},
		{key: "stop-on-exit", scope: "global", options: []string{"on", "off"}},
		{key: "agent", scope: "environment default", options: []string{"opencode", "claude-code"}},
		{key: "image", scope: "environment default", options: image.Supported()},
		{key: "network", scope: "environment default", options: []string{"default", "host"}},
		{key: "git.user.name", scope: "environment default", options: nil, freeform: true},
		{key: "git.user.email", scope: "environment default", options: nil, freeform: true},
	}
	reader := bufio.NewReader(cmd.InOrStdin())
	out := cmd.OutOrStdout()
	p := newConfigPalette(out)

	for {
		cfg, _, err := loadGlobalConfig(factories, cmd.Context())
		if err != nil {
			return err
		}
		if err := printDefaults(cmd, factories, cfg); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, p.paint(p.title, "Edit config")); err != nil {
			return err
		}
		for i, item := range items {
			current := configMenuValue(cfg, item.key)
			optLabel := "options=" + strings.Join(item.options, "|")
			if item.freeform {
				optLabel = "free text (empty to clear)"
			}
			line := fmt.Sprintf("  %s %s %-14s %s %s",
				p.paint(p.value, fmt.Sprintf("[%d]", i+1)),
				p.paint(p.label, item.scope+":"),
				item.key,
				p.paint(p.muted, "current="+current),
				p.paint(p.muted, optLabel),
			)
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(out, p.paint(p.muted, "  [q] quit")); err != nil {
			return err
		}
		if _, err := fmt.Fprint(out, p.paint(p.title, "Select item to edit: ")); err != nil {
			return err
		}
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return fmt.Errorf("read config selection: %w", err)
		}
		choice := strings.TrimSpace(strings.ToLower(line))
		if choice == "" || choice == "q" || choice == "quit" {
			return nil
		}
		idx := -1
		if _, scanErr := fmt.Sscanf(choice, "%d", &idx); scanErr != nil || idx < 1 || idx > len(items) {
			if _, err := fmt.Fprintln(cmd.ErrOrStderr(), p.paint(p.muted, "invalid selection; enter a number or q")); err != nil {
				return err
			}
			if _, err := fmt.Fprintln(out); err != nil {
				return err
			}
			continue
		}
		item := items[idx-1]
		if err := editConfigItem(cmd, factories, reader, cfg, item, p); err != nil {
			if _, writeErr := fmt.Fprintln(cmd.ErrOrStderr(), "error:", err); writeErr != nil {
				return writeErr
			}
		}
		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
	}
}

func configMenuValue(cfg *config.Config, key string) string {
	switch key {
	case "provider":
		return cfg.Defaults.Provider
	case "agent":
		return cfg.Defaults.Agent
	case "image":
		return cfg.Defaults.Image
	case "network":
		return cfg.Defaults.Network
	case "clipboard":
		return cfg.Clipboard
	case "stop-on-exit":
		return cfg.StopOnExit
	case "git.user.name":
		if cfg.Git.UserName == "" {
			return "(not set)"
		}
		return cfg.Git.UserName
	case "git.user.email":
		if cfg.Git.UserEmail == "" {
			return "(not set)"
		}
		return cfg.Git.UserEmail
	default:
		return ""
	}
}

func editConfigItem(cmd *cobra.Command, factories envFactories, reader *bufio.Reader, cfg *config.Config, item configMenuItem, p configPalette) error {
	current := configMenuValue(cfg, item.key)
	optionLabel := strings.Join(item.options, ", ")
	if item.freeform {
		optionLabel = "text, '-' to clear"
	}
	prompt := fmt.Sprintf("New value for %s (%s) [%s]: ", item.key, optionLabel, current)
	if _, err := fmt.Fprint(cmd.OutOrStdout(), p.paint(p.title, prompt)); err != nil {
		return err
	}
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return fmt.Errorf("read %s value: %w", item.key, err)
	}
	value := strings.TrimSpace(line)
	if value == "" {
		return nil
	}
	if item.freeform && value == "-" {
		value = ""
	} else if !item.freeform {
		if err := validateChoice(item.key, value, item.options); err != nil {
			return err
		}
	}

	if item.key == "clipboard" {
		if err := cfg.SetClipboard(value); err != nil {
			return err
		}
		return saveGlobalConfig(factories, cfg)
	}
	if item.key == "stop-on-exit" {
		if err := cfg.SetStopOnExit(value); err != nil {
			return err
		}
		return saveGlobalConfig(factories, cfg)
	}
	if item.key == "git.user.name" || item.key == "git.user.email" {
		next := cfg.Git
		if item.key == "git.user.name" {
			next.UserName = value
		} else {
			next.UserEmail = value
		}
		if err := cfg.SetGit(next); err != nil {
			return err
		}
		return saveGlobalConfig(factories, cfg)
	}

	next := cfg.Defaults
	switch item.key {
	case "provider":
		resolved, err := applyProviderSetting(cmd, factories, value)
		if err != nil {
			return err
		}
		next.Provider = resolved
	case "agent":
		next.Agent = value
	case "image":
		next.Image = value
	case "network":
		next.Network = value
	default:
		return fmt.Errorf("unknown config key %q", item.key)
	}
	if err := cfg.SetDefaults(next); err != nil {
		return err
	}
	return saveGlobalConfig(factories, cfg)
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
		{"stop-on-exit", cfg.StopOnExit},
	}); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out); err != nil {
		return err
	}
	gitName := cfg.Git.UserName
	if gitName == "" {
		gitName = "(not set)"
	}
	gitEmail := cfg.Git.UserEmail
	if gitEmail == "" {
		gitEmail = "(not set)"
	}
	if err := writeSection("Environment defaults", [][2]string{
		{"agent", defaults.Agent},
		{"image", defaults.Image},
		{"network", defaults.Network},
		{"git.user.name", gitName},
		{"git.user.email", gitEmail},
	}); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(out, p.paint(p.muted, "Tip: run `opodmancode config edit` for an interactive menu.")); err != nil {
		return err
	}
	return nil
}
