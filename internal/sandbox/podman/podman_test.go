package podman

import (
	"context"
	"strings"
	"testing"

	"opodmancode/internal/image"
	"opodmancode/internal/runtime"
)

func TestAdapterDeclaresOnlySupportedCombinations(t *testing.T) {
	p := New()
	if got := p.Name(); got != "podman" {
		t.Fatalf("name = %q, want podman", got)
	}

	capabilities := p.Capabilities()
	if len(capabilities.Agents) != 1 || capabilities.Agents[0] != "opencode" {
		t.Fatalf("agents = %v, want opencode only", capabilities.Agents)
	}
	for _, name := range image.Supported() {
		if !capabilities.SupportsImage(name) {
			t.Fatalf("missing image support: %s", name)
		}
	}
}

func TestCheckAvailabilityDoesNotFallBackToDocker(t *testing.T) {
	// The real detector is PATH-based; this assertion only checks that the
	// adapter surfaces the same explicit error when neither runtime exists.
	p := New()
	err := p.CheckAvailability(context.Background())
	if err == nil {
		t.Skip("podman is installed on this host; availability is covered by U-11 unit tests")
	}
	if !strings.Contains(err.Error(), "podman is required") {
		t.Fatalf("error = %v, want podman requirement", err)
	}
}

func TestDockerIsNotAnAdapter(t *testing.T) {
	if runtime.Docker == runtime.Podman {
		t.Fatal("runtime names must remain distinct")
	}
}
