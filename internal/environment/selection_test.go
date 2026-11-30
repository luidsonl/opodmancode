package environment

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"opodmancode/internal/config"
	"opodmancode/internal/image"
)

func seedSelectionEnvironment(t *testing.T, store Store, name, root string) *Config {
	t.Helper()
	cfg, err := New(name, root, "opencode", "podman", image.Debian, "default")
	if err != nil {
		t.Fatalf("new config: %v", err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfg
}

func TestResolverPrefersDeepestCoveringDirectory(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "repo")
	child := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}
	store := Store{Dir: filepath.Join(dir, "envs")}
	parent := seedSelectionEnvironment(t, store, "curious_otter", root)
	seedSelectionEnvironment(t, store, "brave_panda", child)
	resolver := Resolver{Store: store}

	selection, err := resolver.Resolve("", child, config.New())
	if err != nil {
		t.Fatalf("resolve child: %v", err)
	}
	if selection.Config.Name != "brave_panda" || selection.WorkDir != "/workspace" {
		t.Fatalf("selection = %+v, want exact child env", selection)
	}

	grandchild := filepath.Join(child, "internal")
	if err := os.Mkdir(grandchild, 0o700); err != nil {
		t.Fatalf("mkdir grandchild: %v", err)
	}
	selection, err = resolver.Resolve("", grandchild, config.New())
	if err != nil {
		t.Fatalf("resolve grandchild: %v", err)
	}
	if selection.Config.Name != "brave_panda" || selection.WorkDir != "/workspace/internal" {
		t.Fatalf("selection = %+v, want inherited child env", selection)
	}

	other := filepath.Join(root, "web")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatalf("mkdir other: %v", err)
	}
	selection, err = resolver.Resolve("", other, config.New())
	if err != nil {
		t.Fatalf("resolve sibling: %v", err)
	}
	if selection.Config.Name != parent.Name || selection.WorkDir != "/workspace/web" {
		t.Fatalf("selection = %+v, want parent env", selection)
	}
}

func TestDirectoryDepthCountsComponentsNotBytes(t *testing.T) {
	shallowLong := filepath.Join(t.TempDir(), "a-very-long-directory-name")
	deepShort := filepath.Join(t.TempDir(), "a", "b", "c")
	if len(shallowLong) <= len(deepShort) {
		t.Fatalf("test paths do not distinguish byte length: %q vs %q", shallowLong, deepShort)
	}
	if depth(deepShort) <= depth(shallowLong) {
		t.Fatalf("deep path depth %d is not greater than shallow path depth %d", depth(deepShort), depth(shallowLong))
	}
}

func TestResolverUsesSavedPointerAndOverride(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "repo")
	child := filepath.Join(root, "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	store := Store{Dir: filepath.Join(dir, "envs")}
	parent := seedSelectionEnvironment(t, store, "curious_otter", root)
	own := seedSelectionEnvironment(t, store, "brave_panda", child)
	global := config.New()
	if err := global.SetDirectoryEnvironment(child, parent.Name); err != nil {
		t.Fatalf("set pointer: %v", err)
	}
	resolver := Resolver{Store: store}

	selection, err := resolver.Resolve("", child, global)
	if err != nil || selection.Config.Name != parent.Name {
		t.Fatalf("saved selection = %+v, err = %v", selection, err)
	}
	selection, err = resolver.Resolve(own.Name, child, global)
	if err != nil || selection.Config.Name != own.Name || selection.Source != "override" {
		t.Fatalf("override selection = %+v, err = %v", selection, err)
	}
	selected, err := global.DirectoryEnvironment(child)
	if err != nil || selected != parent.Name {
		t.Fatalf("override mutated pointer: %q, %v", selected, err)
	}
}

func TestResolverStalePointerDoesNotFallBack(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: filepath.Join(dir, "envs")}
	seedSelectionEnvironment(t, store, "curious_otter", dir)
	global := config.New()
	if err := global.SetDirectoryEnvironment(dir, "missing_panda"); err != nil {
		t.Fatalf("set pointer: %v", err)
	}
	_, err := (Resolver{Store: store}).Resolve("", dir, global)
	if !errors.Is(err, ErrStalePointer) {
		t.Fatalf("stale pointer error = %v, want ErrStalePointer", err)
	}
}

func TestResolverAmbiguityRequiresUse(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: filepath.Join(dir, "envs")}
	seedSelectionEnvironment(t, store, "curious_otter", dir)
	seedSelectionEnvironment(t, store, "brave_panda", dir)
	_, err := (Resolver{Store: store}).Resolve("", dir, config.New())
	var ambiguous *AmbiguousError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("ambiguity error = %v, want AmbiguousError", err)
	}
	if len(ambiguous.Names) != 2 {
		t.Fatalf("ambiguous names = %v", ambiguous.Names)
	}
}

func TestResolverNoCandidate(t *testing.T) {
	dir := t.TempDir()
	_, err := (Resolver{Store: Store{Dir: filepath.Join(dir, "envs")}}).Resolve("", dir, config.New())
	if !errors.Is(err, ErrNoCandidate) {
		t.Fatalf("no candidate error = %v, want ErrNoCandidate", err)
	}
}

func seedProviderEnvironment(t *testing.T, store Store, name, root, provider string) *Config {
	t.Helper()
	cfg, err := New(name, root, "opencode", provider, image.Debian, "default")
	if err != nil {
		t.Fatalf("new config: %v", err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
	return cfg
}

func TestResolverFiltersInactiveProviderCandidates(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: filepath.Join(dir, "envs")}
	podmanEnv := seedProviderEnvironment(t, store, "curious_otter", dir, "podman")
	dockerEnv := seedProviderEnvironment(t, store, "brave_panda", dir, "docker")

	selected, err := (Resolver{Store: store, ActiveProvider: "podman"}).Resolve("", dir, config.New())
	if err != nil {
		t.Fatalf("resolve podman: %v", err)
	}
	if selected.Config.Name != podmanEnv.Name {
		t.Fatalf("podman-active selection = %q, want %q", selected.Config.Name, podmanEnv.Name)
	}

	selected, err = (Resolver{Store: store, ActiveProvider: "docker"}).Resolve("", dir, config.New())
	if err != nil {
		t.Fatalf("resolve docker: %v", err)
	}
	if selected.Config.Name != dockerEnv.Name {
		t.Fatalf("docker-active selection = %q, want %q", selected.Config.Name, dockerEnv.Name)
	}
}

func TestResolverBlocksExplicitAndSavedInactiveProvider(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: filepath.Join(dir, "envs")}
	seedProviderEnvironment(t, store, "curious_otter", dir, "podman")
	dockerEnv := seedProviderEnvironment(t, store, "brave_panda", dir, "docker")
	resolver := Resolver{Store: store, ActiveProvider: "podman"}

	if _, err := resolver.Resolve(dockerEnv.Name, dir, config.New()); !errors.Is(err, ErrProviderBlocked) {
		t.Fatalf("override error = %v, want ErrProviderBlocked", err)
	}

	global := config.New()
	if err := global.SetDirectoryEnvironment(dir, dockerEnv.Name); err != nil {
		t.Fatalf("set pointer: %v", err)
	}
	if _, err := resolver.Resolve("", dir, global); !errors.Is(err, ErrProviderBlocked) {
		t.Fatalf("saved pointer error = %v, want ErrProviderBlocked", err)
	}
}
