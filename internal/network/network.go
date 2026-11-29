// Package network validates declarative per-environment destination rules. It
// defines policy only; enforcement mechanism is a separate decision (Q-01).
package network

import (
	"fmt"
	"strings"

	"opodmancode/internal/config"
	"opodmancode/internal/sandbox"
)

const (
	ProtocolTCP = "tcp"
	ProtocolUDP = "udp"
)

// ValidateRule checks one destination rule without touching a sandbox.
func ValidateRule(rule sandbox.NetworkRule) error {
	if err := config.ValidateName("network rule name", rule.Name); err != nil {
		return err
	}
	if err := validateHost(rule.Host); err != nil {
		return err
	}
	if rule.Port < 1 || rule.Port > 65535 {
		return fmt.Errorf("invalid network rule port %d", rule.Port)
	}
	if rule.Protocol != ProtocolTCP && rule.Protocol != ProtocolUDP {
		return fmt.Errorf("unsupported network rule protocol %q", rule.Protocol)
	}
	return nil
}

// ValidateRules checks every rule and rejects duplicate names or destinations.
func ValidateRules(rules []sandbox.NetworkRule) error {
	names := make(map[string]bool, len(rules))
	targets := make(map[string]bool, len(rules))
	for _, rule := range rules {
		if err := ValidateRule(rule); err != nil {
			return err
		}
		name := strings.ToLower(rule.Name)
		if names[name] {
			return fmt.Errorf("duplicate network rule name %q", rule.Name)
		}
		names[name] = true
		target := strings.ToLower(rule.Host) + ":" + fmt.Sprint(rule.Port) + "/" + rule.Protocol
		if targets[target] {
			return fmt.Errorf("duplicate network rule destination %s", target)
		}
		targets[target] = true
	}
	return nil
}

// Add returns a rules slice with rule appended after validation.
func Add(rules []sandbox.NetworkRule, rule sandbox.NetworkRule) ([]sandbox.NetworkRule, error) {
	if err := ValidateRules(append(append([]sandbox.NetworkRule(nil), rules...), rule)); err != nil {
		return nil, err
	}
	return append(append([]sandbox.NetworkRule(nil), rules...), rule), nil
}

// Remove revokes a rule by name. A missing rule is an explicit error.
func Remove(rules []sandbox.NetworkRule, name string) ([]sandbox.NetworkRule, error) {
	remaining := make([]sandbox.NetworkRule, 0, len(rules))
	found := false
	for _, rule := range rules {
		if rule.Name == name {
			found = true
			continue
		}
		remaining = append(remaining, rule)
	}
	if !found {
		return nil, fmt.Errorf("network rule %q is not authorized for this environment", name)
	}
	return remaining, nil
}

func validateHost(host string) error {
	if host == "" {
		return fmt.Errorf("network rule host is required")
	}
	if len(host) > 253 || strings.TrimSpace(host) != host {
		return fmt.Errorf("invalid network rule host %q", host)
	}
	for _, r := range host {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || strings.ContainsRune(".-_:", r) {
			continue
		}
		return fmt.Errorf("invalid network rule host %q", host)
	}
	return nil
}
