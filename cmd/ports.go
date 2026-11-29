package cmd

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"opodmancode/internal/sandbox"
)

// addPortCommands exposes the per-environment destination rule policy. Until
// Q-01 is decided these commands record rules only; they do not configure a
// firewall, proxy, or Podman port publishing as outbound control.
func addPortCommands(root *cobra.Command, factories envFactories) {
	portsCmd := &cobra.Command{
		Use:   "ports",
		Short: "Manage destination rules for an environment",
	}

	portsCmd.AddCommand(&cobra.Command{
		Use:   "ls",
		Short: "List destination rules",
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
			rules, err := manager.Ports(name)
			if err != nil {
				return err
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(writer, "NAME\tHOST\tPORT\tPROTOCOL"); err != nil {
				return err
			}
			for _, rule := range rules {
				if _, err := fmt.Fprintf(writer, "%s\t%s\t%d\t%s\n", rule.Name, rule.Host, rule.Port, rule.Protocol); err != nil {
					return err
				}
			}
			if err := writer.Flush(); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Rules are per-environment policy only; outbound enforcement is not implemented (Q-01).")
			return err
		},
	})

	var ruleName, host, protocol string
	var port int
	addCmd := &cobra.Command{
		Use:   "add",
		Short: "Authorize a destination rule for this environment",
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
			rule := sandbox.NetworkRule{Name: ruleName, Host: host, Port: port, Protocol: protocol}
			if err := manager.AddPort(name, rule); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "authorized rule %s (%s:%d/%s)\n", rule.Name, rule.Host, rule.Port, rule.Protocol)
			return err
		},
	}
	addCmd.Flags().StringVar(&ruleName, "name", "", "rule name")
	addCmd.Flags().StringVar(&host, "host", "", "destination host or IP")
	addCmd.Flags().IntVar(&port, "port", 0, "destination port")
	addCmd.Flags().StringVar(&protocol, "protocol", "tcp", "tcp or udp")
	portsCmd.AddCommand(addCmd)

	portsCmd.AddCommand(&cobra.Command{
		Use:   "rm NAME",
		Short: "Revoke a destination rule",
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
			if err := manager.RemovePort(name, args[0]); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "revoked rule %s\n", args[0])
			return err
		},
	})

	root.AddCommand(portsCmd)
}
