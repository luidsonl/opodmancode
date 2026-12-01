package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// NewRootCmd builds the CLI command tree without executing it, so argument
// parsing can be tested without starting a sandbox.
func NewRootCmd(version string) *cobra.Command {
	return buildRootCmd(version, newEnvFactories())
}

func buildRootCmd(version string, factories envFactories) *cobra.Command {
	root := newRootCmd(version, factories)
	addLaunchCommand(root, factories)
	addEnvCommands(root, factories)
	addExecutionCommands(root, factories)
	addConfigCommands(root, factories)
	addWhoamiCommand(root, factories)
	return root
}

func newRootCmd(version string, factories envFactories) *cobra.Command {
	root := &cobra.Command{
		Use:   "opodmancode [PATH]",
		Short: "Open an AI coding agent in a persistent environment for a directory",
		Example: `  opodmancode .                       # open or create the environment for the current directory
  opodmancode /path/to/project        # open or create the environment for a path
  opodmancode --env NAME .            # use a specific environment for this command only`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version,
		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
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

	return root
}
