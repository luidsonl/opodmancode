package cmd

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

// addVolumeCommands exposes the documented per-environment mount policy
// commands. These commands only edit authorization policy; they never create,
// start, or recreate a sandbox.
func addVolumeCommands(root *cobra.Command, factories envFactories) {
	volumesCmd := &cobra.Command{
		Use:   "volumes",
		Short: "Manage host directories authorized for an environment",
	}

	volumesCmd.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: "List authorized host directories",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			name, err := volumeEnvironment(factories, cmd)
			if err != nil {
				return err
			}
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			mounts, err := manager.Volumes(name)
			if err != nil {
				return err
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(writer, "HOST\tTARGET\tMODE"); err != nil {
				return err
			}
			for _, mount := range mounts {
				if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\n", mount.Host, mount.Target, mount.Mode); err != nil {
					return err
				}
			}
			return writer.Flush()
		},
	})

	var readOnly bool
	addCmd := &cobra.Command{
		Use:   "add PATH",
		Short: "Authorize a host directory for this environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := volumeEnvironment(factories, cmd)
			if err != nil {
				return err
			}
			mode := "rw"
			if readOnly {
				mode = "ro"
			}
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			mount, err := manager.AddVolume(name, args[0], mode)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "authorized %s -> %s (%s)\n", mount.Host, mount.Target, mount.Mode)
			return err
		},
	}
	addCmd.Flags().BoolVar(&readOnly, "read-only", false, "authorize the directory as read-only")
	volumesCmd.AddCommand(addCmd)

	volumesCmd.AddCommand(&cobra.Command{
		Use:   "rm PATH",
		Short: "Revoke a host directory authorization",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := volumeEnvironment(factories, cmd)
			if err != nil {
				return err
			}
			manager, err := factories.manager()
			if err != nil {
				return err
			}
			if err := manager.RemoveVolume(name, args[0]); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "revoked %s\n", args[0])
			return err
		},
	})

	root.AddCommand(volumesCmd)
}

func volumeEnvironment(factories envFactories, cmd *cobra.Command) (string, error) {
	name, err := resolveEnvironmentName(factories, cmd, nil)
	if err != nil {
		return "", activeEnvironmentError(err)
	}
	return name, nil
}
