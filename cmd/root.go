package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// NewRootCmd builds the CLI command tree without executing it, so argument
// parsing can be tested without starting a sandbox.
func NewRootCmd(version string) *cobra.Command {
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

	return root
}
