package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"opodmancode/internal/runtime"
)

var setupRuntimeDetect = runtime.Detect

// NewRootCmd builds the CLI command tree without executing it, so argument
// parsing can be tested without starting a sandbox.
func NewRootCmd(version string) *cobra.Command {
	factories := newEnvFactories()
	root := newRootCmd(version, newAppFactories())
	addEnvCommands(root, factories)
	addVolumeCommands(root, factories)
	addPortCommands(root, factories)
	addExecutionCommands(root, factories)
	addLaunchCommand(root, factories)
	addAuthCommand(root, factories)
	return root
}

func newRootCmd(version string, factories appFactories) *cobra.Command {
	root := &cobra.Command{
		Use:           "opodmancode",
		Short:         "Manage persistent isolated development environments for AI coding agents",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version,
	}

	root.PersistentFlags().String("env", "", "environment to use for this command only")

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the CLI version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), version)
			return err
		},
	})

	addSetupCommands(root, factories)

	return root
}
