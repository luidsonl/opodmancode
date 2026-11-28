package registry

import (
	"errors"
	"testing"
)

func TestRegisterResolveAndNames(t *testing.T) {
	r := New[int]()
	if err := r.Register("podman", 1); err != nil {
		t.Fatalf("register podman: %v", err)
	}
	if err := r.Register("opencode", 2); err != nil {
		t.Fatalf("register opencode: %v", err)
	}

	got, err := r.Resolve("podman")
	if err != nil || got != 1 {
		t.Fatalf("resolve podman = %d, %v", got, err)
	}

	names := r.Names()
	if len(names) != 2 || names[0] != "opencode" || names[1] != "podman" {
		t.Fatalf("names = %v, want sorted identifiers", names)
	}
}

func TestDuplicateRegistrationFailsExplicitly(t *testing.T) {
	r := New[string]()
	if err := r.Register("podman", "first"); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := r.Register("podman", "second"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate error = %v, want ErrDuplicate", err)
	}
	if got, _ := r.Resolve("podman"); got != "first" {
		t.Fatalf("value changed to %q", got)
	}
}

func TestUnsupportedIdentifierFailsWithoutFallback(t *testing.T) {
	r := New[string]()
	if _, err := r.Resolve("docker"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("resolve error = %v, want ErrNotFound", err)
	}
}

func TestInvalidIdentifierFails(t *testing.T) {
	r := New[string]()
	for _, name := range []string{"", "../podman", "a/b"} {
		if err := r.Register(name, "value"); err == nil {
			t.Fatalf("register %q: expected error", name)
		}
	}
}
