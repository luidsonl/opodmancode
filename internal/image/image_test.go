package image

import (
	"strings"
	"testing"
)

func TestDefaultAndSupported(t *testing.T) {
	if got := Default(); got != Debian {
		t.Fatalf("default = %q, want %q", got, Debian)
	}

	got := Supported()
	if len(got) != 2 || got[0] != Debian || got[1] != Alpine {
		t.Fatalf("supported = %v, want [%s %s]", got, Debian, Alpine)
	}

	got[0] = "mutated"
	if Supported()[0] != Debian {
		t.Fatal("Supported returned a mutable internal slice")
	}
}

func TestValidate(t *testing.T) {
	for _, name := range []string{Debian, Alpine} {
		if err := Validate(name); err != nil {
			t.Fatalf("validate %q: %v", name, err)
		}
	}

	err := Validate("ubuntu:24.04")
	if err == nil {
		t.Fatal("expected unsupported image error")
	}
	if !strings.Contains(err.Error(), "unsupported base image") {
		t.Fatalf("error = %q", err)
	}
}
