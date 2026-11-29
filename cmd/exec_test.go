package cmd

import (
	"errors"
	"strings"
	"testing"
)

func TestExecForwardsArgvAndStdio(t *testing.T) {
	factories, provider := envTestFactories(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}

	stdin := strings.NewReader("input")
	out, err := executeExecution(t, factories, stdin,
		"exec", "development", "--", "node", "--version",
	)
	if err != nil {
		t.Fatalf("exec: %v\n%s", err, out)
	}

	target := provider.sandboxes[environmentContainerName("development")]
	if target == nil {
		t.Fatal("sandbox was not created")
	}
	if len(target.commands) != 1 || strings.Join(target.commands[0], " ") != "node --version" {
		t.Fatalf("commands = %v", target.commands)
	}
	options := target.execOptions[0]
	if options.WorkingDir != "/workspace" || options.TTY {
		t.Fatalf("exec options = %+v", options)
	}
	if options.Stdin != stdin || options.Stdout == nil || options.Stderr == nil {
		t.Fatalf("stdio was not forwarded: %+v", options)
	}
}

func TestShellForwardsForcedTTY(t *testing.T) {
	factories, provider := envTestFactories(t)
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}

	stdin := strings.NewReader("input")
	out, err := executeExecution(t, factories, stdin, "shell", "development", "--tty=true")
	if err != nil {
		t.Fatalf("shell: %v\n%s", err, out)
	}

	target := provider.sandboxes[environmentContainerName("development")]
	if len(target.shellOptions) != 1 {
		t.Fatalf("shell options = %v", target.shellOptions)
	}
	options := target.shellOptions[0]
	if !options.TTY || options.Stdin != stdin || options.WorkingDir != "/workspace" {
		t.Fatalf("shell options = %+v", options)
	}
}

func TestExecAndShellInheritAgentStateEnvironment(t *testing.T) {
	factories, provider, agentInstance := envTestFactoriesWithAgent(t)
	agentInstance.env = []string{"HOME=/state/home", "XDG_CACHE_HOME=/state/home/.cache"}
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}

	if _, err := executeExecution(t, factories, strings.NewReader(""), "exec", "development", "--", "true"); err != nil {
		t.Fatalf("exec: %v", err)
	}
	if _, err := executeExecution(t, factories, strings.NewReader(""), "shell", "development", "--tty=true"); err != nil {
		t.Fatalf("shell: %v", err)
	}

	target := provider.sandboxes[environmentContainerName("development")]
	for _, got := range [][]string{target.execOptions[0].Env, target.shellOptions[0].Env} {
		if len(got) != 2 || got[0] != "HOME=/state/home" || got[1] != "XDG_CACHE_HOME=/state/home/.cache" {
			t.Fatalf("state env = %v", got)
		}
	}
}

func TestExecReturnsActionableProviderError(t *testing.T) {
	factories, provider := envTestFactories(t)
	provider.execErr = errors.New("permission denied")
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}

	out, err := executeExecution(t, factories, strings.NewReader(""), "exec", "development", "--", "true")
	if err == nil {
		t.Fatalf("expected exec error\n%s", out)
	}
	for _, want := range []string{"development", "podman", "permission denied"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}

func TestExecRequiresEnvironmentResolution(t *testing.T) {
	factories, _ := envTestFactories(t)

	out, err := executeExecution(t, factories, strings.NewReader(""), "exec", "--", "node", "--version")
	if err == nil || !strings.Contains(err.Error(), "config") {
		t.Fatalf("exec without active env error = %v\n%s", err, out)
	}
}

func environmentContainerName(name string) string {
	return "opodmancode-" + name
}
