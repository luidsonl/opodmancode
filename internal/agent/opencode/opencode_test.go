package opencode

import (
	"testing"

	"opodmancode/internal/image"
)

func TestAdapterDeclaresOnlySupportedCombinations(t *testing.T) {
	a := New()
	if got := a.Name(); got != "opencode" {
		t.Fatalf("name = %q, want opencode", got)
	}

	capabilities := a.Capabilities()
	if len(capabilities.Providers) != 1 || capabilities.Providers[0] != "podman" {
		t.Fatalf("providers = %v, want podman only", capabilities.Providers)
	}
	if len(capabilities.Images) != len(image.Supported()) {
		t.Fatalf("images = %v, want supported set", capabilities.Images)
	}
	for _, name := range image.Supported() {
		if !capabilities.SupportsImage(name) {
			t.Fatalf("missing image support: %s", name)
		}
	}
}
