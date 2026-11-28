package app

import (
	"context"
	"strings"
	"testing"

	"opodmancode/internal/agent"
	"opodmancode/internal/sandbox"
)

type fakeAgent struct {
	name      string
	providers []string
	images    []string
}

func (f fakeAgent) Name() string { return f.name }

func (f fakeAgent) Capabilities() agent.Capabilities {
	return agent.Capabilities{Providers: f.providers, Images: f.images}
}

func (fakeAgent) CheckAvailability(context.Context) error { return nil }

func (fakeAgent) Install(context.Context, sandbox.Sandbox) error { return nil }

func (fakeAgent) Configure(context.Context, sandbox.Sandbox, agent.Config) error { return nil }

func (fakeAgent) Launch(context.Context, sandbox.Sandbox, agent.LaunchOptions) error { return nil }

func (fakeAgent) Version(context.Context, sandbox.Sandbox) (string, error) { return "v-test", nil }

type fakeProvider struct {
	name   string
	agents []string
	images []string
}

func (f fakeProvider) Name() string { return f.name }

func (f fakeProvider) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{Agents: f.agents, Images: f.images}
}

func (fakeProvider) CheckAvailability(context.Context) error { return nil }

func (fakeProvider) Create(context.Context, sandbox.Config) (sandbox.Sandbox, error) {
	return nil, nil
}

func (fakeProvider) Attach(context.Context, string) (sandbox.Sandbox, error) { return nil, nil }

func (fakeProvider) Remove(context.Context, string) error { return nil }

func (fakeProvider) EnsureVolume(context.Context, string, map[string]string) error { return nil }

func (fakeProvider) RemoveVolume(context.Context, string) error { return nil }

var (
	_ agent.Agent             = fakeAgent{}
	_ sandbox.SandboxProvider = fakeProvider{}
)

func TestCheckCompatibilityAcceptsDeclaredCombination(t *testing.T) {
	a := fakeAgent{name: "opencode", providers: []string{"podman"}, images: []string{"debian:12-slim"}}
	p := fakeProvider{name: "podman", agents: []string{"opencode"}, images: []string{"debian:12-slim"}}

	if err := CheckCompatibility(a, p, "debian:12-slim"); err != nil {
		t.Fatalf("compatibility check: %v", err)
	}
}

func TestCheckCompatibilityRejectsUnsupportedCombinations(t *testing.T) {
	tests := []struct {
		name     string
		agent    fakeAgent
		provider fakeProvider
		image    string
		want     string
	}{
		{
			name:     "agent does not support provider",
			agent:    fakeAgent{name: "opencode", providers: []string{"other"}, images: []string{"debian:12-slim"}},
			provider: fakeProvider{name: "podman", agents: []string{"opencode"}, images: []string{"debian:12-slim"}},
			image:    "debian:12-slim",
			want:     `agent "opencode" does not declare support for provider "podman"`,
		},
		{
			name:     "provider does not support agent",
			agent:    fakeAgent{name: "opencode", providers: []string{"podman"}, images: []string{"debian:12-slim"}},
			provider: fakeProvider{name: "podman", agents: []string{"other"}, images: []string{"debian:12-slim"}},
			image:    "debian:12-slim",
			want:     `provider "podman" does not declare support for agent "opencode"`,
		},
		{
			name:     "agent does not support image",
			agent:    fakeAgent{name: "opencode", providers: []string{"podman"}, images: []string{"alpine:3.20"}},
			provider: fakeProvider{name: "podman", agents: []string{"opencode"}, images: []string{"debian:12-slim", "alpine:3.20"}},
			image:    "debian:12-slim",
			want:     `agent "opencode" does not declare support for image "debian:12-slim"`,
		},
		{
			name:     "provider does not support image",
			agent:    fakeAgent{name: "opencode", providers: []string{"podman"}, images: []string{"debian:12-slim", "alpine:3.20"}},
			provider: fakeProvider{name: "podman", agents: []string{"opencode"}, images: []string{"alpine:3.20"}},
			image:    "debian:12-slim",
			want:     `provider "podman" does not declare support for image "debian:12-slim"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckCompatibility(tt.agent, tt.provider, tt.image)
			if err == nil {
				t.Fatal("expected compatibility error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %q, want substring %q", err, tt.want)
			}
		})
	}
}

func TestCheckCompatibilityRequiresInputs(t *testing.T) {
	if err := CheckCompatibility(nil, nil, "debian:12-slim"); err == nil {
		t.Fatal("expected nil-agent error")
	}
	a := fakeAgent{name: "opencode", providers: []string{"podman"}, images: []string{"debian:12-slim"}}
	if err := CheckCompatibility(a, nil, "debian:12-slim"); err == nil {
		t.Fatal("expected nil-provider error")
	}
	p := fakeProvider{name: "podman", agents: []string{"opencode"}, images: []string{"debian:12-slim"}}
	if err := CheckCompatibility(a, p, ""); err == nil {
		t.Fatal("expected empty-image error")
	}
}
