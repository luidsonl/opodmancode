package cmd

import (
	"strings"
	"testing"
)

func TestAuthPrintsGuidanceAndOpensShellWithoutCredentialInjection(t *testing.T) {
	factories, provider, agentInstance := envTestFactoriesWithAgent(t)
	agentInstance.env = []string{"HOME=/state/home"}
	if _, err := executeEnv(t, factories, "env", "create", "development"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := executeEnv(t, factories, "env", "use", "development"); err != nil {
		t.Fatalf("use: %v", err)
	}

	stdin := strings.NewReader("terminal input")
	out, err := executeExecution(t, factories, stdin, "auth", "--tty=true")
	if err != nil {
		t.Fatalf("auth: %v\n%s", err, out)
	}
	for _, want := range []string{"fake auth instructions", "fake-agent auth login"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q does not contain %q", out, want)
		}
	}

	target := provider.sandboxes[environmentContainerName("development")]
	if len(target.shellOptions) != 1 {
		t.Fatalf("shell options = %v", target.shellOptions)
	}
	options := target.shellOptions[0]
	if !options.TTY || options.Stdin != stdin || options.WorkingDir != "/workspace" {
		t.Fatalf("shell options = %+v", options)
	}
	if len(options.Env) != 1 || options.Env[0] != "HOME=/state/home" {
		t.Fatalf("auth shell did not inherit state env: %v", options.Env)
	}
	if len(target.commands) != 0 {
		t.Fatalf("auth executed commands instead of handing off to a shell: %v", target.commands)
	}
}

func TestAuthRequiresExistingEnvironment(t *testing.T) {
	factories, _, _ := envTestFactoriesWithAgent(t)

	out, err := executeExecution(t, factories, strings.NewReader(""), "auth", "missing")
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("auth missing environment error = %v\n%s", err, out)
	}
}
