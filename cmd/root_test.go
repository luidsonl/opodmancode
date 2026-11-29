package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	root := NewRootCmd("v-test")
	var out, errOut bytes.Buffer
	root.SetArgs([]string{"version"})
	root.SetOut(&out)
	root.SetErr(&errOut)

	if err := root.Execute(); err != nil {
		t.Fatalf("execute version: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != "v-test" {
		t.Fatalf("version output = %q, want %q", got, "v-test")
	}
	if errOut.Len() != 0 {
		t.Fatalf("unexpected stderr: %q", errOut.String())
	}
}

func TestEnvFlagIsParsedWithoutChangingOtherState(t *testing.T) {
	root := NewRootCmd("v-test")
	var out bytes.Buffer
	root.SetArgs([]string{"--env", "development", "version"})
	root.SetOut(&out)
	root.SetErr(&out)

	if err := root.Execute(); err != nil {
		t.Fatalf("execute with --env: %v", err)
	}
	got, err := root.PersistentFlags().GetString("env")
	if err != nil {
		t.Fatalf("read env flag: %v", err)
	}
	if got != "development" {
		t.Fatalf("env flag = %q, want %q", got, "development")
	}
}

func TestPortsCommandIsNotRegistered(t *testing.T) {
	root := NewRootCmd("v-test")
	for _, command := range root.Commands() {
		if command.Name() == "ports" {
			t.Fatal("ports command must not be registered: v1 has no network policy")
		}
	}

	var out bytes.Buffer
	root.SetArgs([]string{"ports"})
	root.SetOut(&out)
	root.SetErr(&out)
	if err := root.Execute(); err == nil {
		t.Fatal("expected ports to be an unknown command")
	}
}

func TestUnknownCommandFailsExplicitly(t *testing.T) {
	root := NewRootCmd("v-test")
	var out bytes.Buffer
	root.SetArgs([]string{"bogus"})
	root.SetOut(&out)
	root.SetErr(&out)

	if err := root.Execute(); err == nil {
		t.Fatal("expected unknown command error")
	}
}
