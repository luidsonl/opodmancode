package names

import (
	"strings"
	"testing"
)

func TestGenerateUsesAdjectiveAnimalAndAvoidsCollisions(t *testing.T) {
	original := randomIndex
	defer func() { randomIndex = original }()

	calls := 0
	randomIndex = func(length int) (int, error) {
		calls++
		if length != len(adjectives) && length != len(animals) {
			t.Fatalf("unexpected pick length %d", length)
		}
		return 0, nil
	}

	used := map[string]bool{"brave_badger": true, "brave_badger_2": true}
	got, err := Generate(func(name string) bool { return used[name] })
	if err != nil {
		t.Fatalf("generate name: %v", err)
	}
	if got != "brave_badger_3" {
		t.Fatalf("name = %q, want brave_badger_3", got)
	}
	if calls == 0 {
		t.Fatal("random source was not used")
	}
}

func TestGeneratedNameShape(t *testing.T) {
	got, err := Generate(nil)
	if err != nil {
		t.Fatalf("generate name: %v", err)
	}
	parts := strings.Split(got, "_")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		t.Fatalf("generated name %q is not adjective_animal", got)
	}
}
