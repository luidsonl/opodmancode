package cmd

import (
	"strings"
	"testing"
)

func TestPortCommandsManageRulesPerEnvironment(t *testing.T) {
	factories, _ := envTestFactories(t)
	for _, name := range []string{"development", "production"} {
		if _, err := executeEnv(t, factories, "env", "create", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	out, err := executeEnv(t, factories, "ports", "add", "--name", "mcp", "--host", "host.containers.internal", "--port", "3000", "--protocol", "tcp")
	if err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	if !strings.Contains(out, "mcp") || strings.Contains(out, "-p ") {
		t.Fatalf("add output = %q", out)
	}

	out, err = executeEnv(t, factories, "ports", "ls")
	if err != nil {
		t.Fatalf("ls: %v\n%s", err, out)
	}
	for _, want := range []string{"NAME", "mcp", "host.containers.internal", "3000", "tcp", "policy only", "Q-01"} {
		if !strings.Contains(out, want) {
			t.Fatalf("ls output %q does not contain %q", out, want)
		}
	}

	out, err = executeEnv(t, factories, "ports", "ls", "--env", "production")
	if err != nil || strings.Contains(out, "mcp") {
		t.Fatalf("rule leaked to another environment: %q, %v", out, err)
	}

	out, err = executeEnv(t, factories, "ports", "rm", "mcp")
	if err != nil {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	out, err = executeEnv(t, factories, "ports", "ls")
	if err != nil || strings.Contains(out, "mcp") {
		t.Fatalf("rule was not revoked: %q, %v", out, err)
	}
}

func TestPortCommandsRejectUnsafeRules(t *testing.T) {
	factories, _ := envTestFactories(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	cases := [][]string{
		{"ports", "add", "--name", "mcp", "--host", "bad host", "--port", "3000"},
		{"ports", "add", "--name", "mcp", "--host", "localhost", "--port", "70000"},
		{"ports", "add", "--name", "../mcp", "--host", "localhost", "--port", "3000"},
		{"ports", "add", "--name", "mcp", "--host", "localhost", "--port", "3000", "--protocol", "icmp"},
	}
	for _, args := range cases {
		if _, err := executeEnv(t, factories, args...); err == nil {
			t.Fatalf("%v: expected validation error", args)
		}
	}
}
