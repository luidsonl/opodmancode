package network

import (
	"strings"
	"testing"

	"opodmancode/internal/sandbox"
)

func TestValidateRulesAcceptsTCPAndUDPAndRejectsUnsafeRules(t *testing.T) {
	rules := []sandbox.NetworkRule{
		{Name: "mcp-filesystem", Host: "host.containers.internal", Port: 3000, Protocol: ProtocolTCP},
		{Name: "dns", Host: "127.0.0.1", Port: 53, Protocol: ProtocolUDP},
	}
	if err := ValidateRules(rules); err != nil {
		t.Fatalf("valid rules: %v", err)
	}

	cases := []struct {
		name string
		rule sandbox.NetworkRule
	}{
		{name: "empty name", rule: sandbox.NetworkRule{Host: "localhost", Port: 80, Protocol: ProtocolTCP}},
		{name: "path in name", rule: sandbox.NetworkRule{Name: "../etc", Host: "localhost", Port: 80, Protocol: ProtocolTCP}},
		{name: "empty host", rule: sandbox.NetworkRule{Name: "svc", Port: 80, Protocol: ProtocolTCP}},
		{name: "host with spaces", rule: sandbox.NetworkRule{Name: "svc", Host: "bad host", Port: 80, Protocol: ProtocolTCP}},
		{name: "host with path", rule: sandbox.NetworkRule{Name: "svc", Host: "host/path", Port: 80, Protocol: ProtocolTCP}},
		{name: "zero port", rule: sandbox.NetworkRule{Name: "svc", Host: "localhost", Port: 0, Protocol: ProtocolTCP}},
		{name: "high port", rule: sandbox.NetworkRule{Name: "svc", Host: "localhost", Port: 65536, Protocol: ProtocolTCP}},
		{name: "bad protocol", rule: sandbox.NetworkRule{Name: "svc", Host: "localhost", Port: 80, Protocol: "icmp"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateRule(tc.rule); err == nil {
				t.Fatalf("expected error for %+v", tc.rule)
			}
		})
	}
}

func TestValidateRulesRejectsDuplicateNamesAndDestinations(t *testing.T) {
	rules := []sandbox.NetworkRule{{Name: "svc", Host: "localhost", Port: 3000, Protocol: ProtocolTCP}}
	duplicateName := append(append([]sandbox.NetworkRule(nil), rules...), sandbox.NetworkRule{Name: "svc", Host: "example.com", Port: 80, Protocol: ProtocolTCP})
	if err := ValidateRules(duplicateName); err == nil || !strings.Contains(err.Error(), "duplicate network rule name") {
		t.Fatalf("duplicate name error = %v", err)
	}
	duplicateTarget := append(append([]sandbox.NetworkRule(nil), rules...), sandbox.NetworkRule{Name: "other", Host: "localhost", Port: 3000, Protocol: ProtocolTCP})
	if err := ValidateRules(duplicateTarget); err == nil || !strings.Contains(err.Error(), "duplicate network rule destination") {
		t.Fatalf("duplicate destination error = %v", err)
	}
}

func TestAddAndRemoveRules(t *testing.T) {
	rule := sandbox.NetworkRule{Name: "svc", Host: "localhost", Port: 3000, Protocol: ProtocolTCP}
	rules, err := Add(nil, rule)
	if err != nil || len(rules) != 1 || rules[0] != rule {
		t.Fatalf("add = %v, %v", rules, err)
	}
	if _, err := Add(rules, rule); err == nil {
		t.Fatal("duplicate rule was accepted")
	}
	remaining, err := Remove(rules, "svc")
	if err != nil || len(remaining) != 0 {
		t.Fatalf("remove = %v, %v", remaining, err)
	}
	if _, err := Remove(remaining, "svc"); err == nil {
		t.Fatal("removing a missing rule should fail")
	}
}
