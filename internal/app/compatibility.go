// Package app orchestrates core behavior without depending on concrete agents
// or providers. Compatibility facts are declared by adapters (ADR-0001).
package app

import (
	"errors"
	"fmt"

	"opodmancode/internal/agent"
	"opodmancode/internal/sandbox"
)

// CheckCompatibility validates an agent/provider/image combination before any
// lifecycle action. Unsupported combinations fail explicitly; there is no
// fallback to another agent, provider, or image.
func CheckCompatibility(a agent.Agent, p sandbox.SandboxProvider, image string) error {
	if a == nil {
		return errors.New("agent is nil")
	}
	if p == nil {
		return errors.New("sandbox provider is nil")
	}
	if image == "" {
		return errors.New("base image is required")
	}

	if !a.Capabilities().SupportsProvider(p.Name()) {
		return fmt.Errorf("agent %q does not declare support for provider %q", a.Name(), p.Name())
	}
	if !p.Capabilities().SupportsAgent(a.Name()) {
		return fmt.Errorf("provider %q does not declare support for agent %q", p.Name(), a.Name())
	}
	if !a.Capabilities().SupportsImage(image) {
		return fmt.Errorf("agent %q does not declare support for image %q", a.Name(), image)
	}
	if !p.Capabilities().SupportsImage(image) {
		return fmt.Errorf("provider %q does not declare support for image %q", p.Name(), image)
	}
	return nil
}
