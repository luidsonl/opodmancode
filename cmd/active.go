package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"opodmancode/internal/config"
	"opodmancode/internal/environment"
)

func loadGlobalConfig(factories envFactories) (*config.Config, error) {
	if factories.configPath == nil {
		return nil, errors.New("config path is not configured")
	}
	path, err := factories.configPath()
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	return config.Load(path)
}

func saveGlobalConfig(factories envFactories, cfg *config.Config) error {
	if factories.configPath == nil {
		return errors.New("config path is not configured")
	}
	path, err := factories.configPath()
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	return config.Save(path, cfg)
}

func activeEnvironmentName(factories envFactories) (string, error) {
	cfg, err := loadGlobalConfig(factories)
	if err != nil {
		return "", err
	}
	return cfg.ActiveEnvironment()
}

func activeMarker(factories envFactories) string {
	name, err := activeEnvironmentName(factories)
	if err != nil {
		return ""
	}
	return name
}

func resolveEnvironmentName(factories envFactories, cmd *cobra.Command, args []string) (string, error) {
	if len(args) > 1 {
		return "", fmt.Errorf("expected at most one environment name")
	}
	if len(args) == 1 {
		return args[0], nil
	}

	override, err := cmd.Root().PersistentFlags().GetString("env")
	if err != nil {
		return "", fmt.Errorf("read --env: %w", err)
	}
	if override != "" {
		return override, nil
	}
	return activeEnvironmentName(factories)
}

func requireExistingEnvironment(factories envFactories, name string) (*environment.Config, error) {
	manager, err := factories.manager()
	if err != nil {
		return nil, err
	}
	cfg, err := manager.Get(name)
	if err != nil {
		return nil, fmt.Errorf("environment %q: %w", name, err)
	}
	return cfg, nil
}

func addActiveEnvCommands(root *cobra.Command, factories envFactories, envCmd *cobra.Command) {
	envCmd.AddCommand(&cobra.Command{
		Use:   "use NAME",
		Short: "Select the active environment without changing sandbox state",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := requireExistingEnvironment(factories, args[0]); err != nil {
				return err
			}

			cfg, err := loadGlobalConfig(factories)
			if errors.Is(err, config.ErrNotInitialized) {
				cfg = config.New()
			} else if err != nil {
				return err
			}
			if err := cfg.SetActiveEnvironment(args[0]); err != nil {
				return err
			}
			if err := saveGlobalConfig(factories, cfg); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "active environment: %s\n", args[0])
			return err
		},
	})

	envCmd.AddCommand(&cobra.Command{
		Use:   "current",
		Short: "Print the active environment",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			name, err := activeEnvironmentName(factories)
			if err != nil {
				return activeEnvironmentError(err)
			}
			cfg, err := requireExistingEnvironment(factories, name)
			if err != nil {
				return fmt.Errorf("active environment %q is unavailable: %w; run `opodmancode env use NAME`", name, err)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s (id: %s)\n", cfg.Name, cfg.ID)
			return err
		},
	})
}

func planActiveReplacement(factories envFactories, removedName string, clearActive bool, replacement string) (*config.Config, string, error) {
	cfg, err := loadGlobalConfig(factories)
	if errors.Is(err, config.ErrNotInitialized) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	active, err := cfg.ActiveEnvironment()
	if errors.Is(err, config.ErrNoActiveEnvironment) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if active != removedName {
		return nil, active, nil
	}

	if clearActive && replacement != "" {
		return nil, active, errors.New("use either --clear-active or --use NAME, not both")
	}
	if replacement != "" {
		if replacement == removedName {
			return nil, active, errors.New("replacement environment must be different from the removed environment")
		}
		if _, err := requireExistingEnvironment(factories, replacement); err != nil {
			return nil, active, err
		}
		if err := cfg.SetActiveEnvironment(replacement); err != nil {
			return nil, active, err
		}
		return cfg, active, nil
	}
	if clearActive {
		cfg.ClearActiveEnvironment()
		return cfg, active, nil
	}
	return nil, active, fmt.Errorf("environment %q is active; rerun with --use NAME or --clear-active", removedName)
}

func activeEnvironmentError(err error) error {
	if errors.Is(err, config.ErrNotInitialized) {
		return fmt.Errorf("%w; run `opodmancode init`", err)
	}
	if errors.Is(err, config.ErrNoActiveEnvironment) {
		return fmt.Errorf("%w; run `opodmancode env use NAME`", err)
	}
	return err
}
