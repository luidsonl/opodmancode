package cmd

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"opodmancode/internal/config"
	"opodmancode/internal/environment"
	"opodmancode/internal/image"
	"opodmancode/internal/terminal"
)

type creationOptions struct {
	Name       string
	Agent      string
	Provider   string
	Image      string
	Network    string
	isTerminal func(io.Reader) bool
}

func addCreationFlags(cmd *cobra.Command, options *creationOptions) {
	options.isTerminal = terminal.IsTerminal
	cmd.Flags().StringVar(&options.Name, "name", "", "environment name (default: generated adjective_animal name)")
	cmd.Flags().StringVar(&options.Agent, "agent", "", "agent identifier (skip prompt)")
	cmd.Flags().StringVar(&options.Provider, "provider", "", "sandbox provider identifier (skip prompt)")
	cmd.Flags().StringVar(&options.Image, "image", "", "supported base image (skip prompt)")
	cmd.Flags().StringVar(&options.Network, "network", "", "network mode: default or host (skip prompt)")
}

func (o creationOptions) resolve(cmd *cobra.Command, defaults config.Defaults, in io.Reader, out io.Writer) (environment.CreateOptions, error) {
	if o.Name != "" {
		if err := config.ValidateEnvironmentName(o.Name); err != nil {
			return environment.CreateOptions{}, err
		}
	}
	agentName := o.Agent
	if agentName == "" {
		agentName = defaults.Agent
	}
	providerName := o.Provider
	if providerName == "" {
		providerName = defaults.Provider
	}
	imageName := o.Image
	if imageName == "" {
		imageName = defaults.Image
	}
	networkMode := o.Network
	if networkMode == "" {
		networkMode = defaults.Network
	}

	var err error
	reader := bufio.NewReader(in)
	isTerminal := o.isTerminal
	if isTerminal == nil {
		isTerminal = terminal.IsTerminal
	}
	if isTerminal(in) {
		if !cmd.Flags().Changed("agent") {
			agentName, err = prompt(out, reader, "Agent", []string{"opencode", "claude-code"}, agentName)
			if err != nil {
				return environment.CreateOptions{}, err
			}
		}
		if !cmd.Flags().Changed("image") {
			imageName, err = prompt(out, reader, "Image", image.Supported(), imageName)
			if err != nil {
				return environment.CreateOptions{}, err
			}
		}
		if !cmd.Flags().Changed("network") {
			networkMode, err = prompt(out, reader, "Network", []string{"default", "host"}, networkMode)
			if err != nil {
				return environment.CreateOptions{}, err
			}
		}
	}

	if err := validateChoice("agent", agentName, []string{"opencode", "claude-code"}); err != nil {
		return environment.CreateOptions{}, err
	}
	if err := validateChoice("provider", providerName, []string{"podman", "docker"}); err != nil {
		return environment.CreateOptions{}, err
	}
	if providerName != defaults.Provider {
		return environment.CreateOptions{}, fmt.Errorf("provider %q does not match active provider %q; run `opodmancode config provider %s` to switch or omit --provider", providerName, defaults.Provider, providerName)
	}
	if err := image.Validate(imageName); err != nil {
		return environment.CreateOptions{}, err
	}
	if err := config.ValidateNetwork(networkMode); err != nil {
		return environment.CreateOptions{}, err
	}
	return environment.CreateOptions{
		Name:     o.Name,
		Agent:    agentName,
		Provider: providerName,
		Image:    imageName,
		Network:  networkMode,
	}, nil
}

func prompt(out io.Writer, in *bufio.Reader, label string, options []string, fallback string) (string, error) {
	if _, err := fmt.Fprintf(out, "%s (%s) [%s]: ", label, strings.Join(options, ", "), fallback); err != nil {
		return "", err
	}
	line, err := in.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read %s choice: %w", strings.ToLower(label), err)
	}
	value := strings.TrimSpace(line)
	if value == "" {
		return fallback, nil
	}
	return value, nil
}

func validateChoice(field, value string, allowed []string) error {
	for _, candidate := range allowed {
		if value == candidate {
			return nil
		}
	}
	return fmt.Errorf("unsupported %s %q; supported: %s", field, value, strings.Join(allowed, ", "))
}
