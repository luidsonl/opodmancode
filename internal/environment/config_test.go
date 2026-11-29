package environment

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/config"
	"opodmancode/internal/image"
)

func TestNewBuildsDirectoryMountAndMetadata(t *testing.T) {
	dir := t.TempDir()
	cfg, err := New("curious_otter", dir, "opencode", "podman", image.Debian, "host")
	if err != nil {
		t.Fatalf("new config: %v", err)
	}
	if cfg.Directory != dir || cfg.Mount.Host != dir || cfg.Mount.Target != "/workspace" || cfg.Mount.Mode != "rw" {
		t.Fatalf("directory/mount = %q / %+v", cfg.Directory, cfg.Mount)
	}
	if cfg.Sandbox.ContainerName != "opodmancode-curious_otter" || cfg.Sandbox.Network != "host" {
		t.Fatalf("sandbox = %+v", cfg.Sandbox)
	}
	labels := cfg.Labels()
	for key, want := range map[string]string{
		"environment-name": "curious_otter",
		"directory":        dir,
		"workspace":        "/workspace",
		"agent":            "opencode",
		"provider":         "podman",
		"image":            image.Debian,
		"network":          "host",
	} {
		if labels[key] != want {
			t.Fatalf("label %s = %q, want %q", key, labels[key], want)
		}
	}
	if !strings.Contains(labels["mounts"], dir) {
		t.Fatalf("mounts label = %q, want directory", labels["mounts"])
	}
	var mounts []struct{ Target string }
	if err := json.Unmarshal([]byte(labels["mounts"]), &mounts); err != nil || len(mounts) != 1 {
		t.Fatalf("mounts label is not JSON: %q (%v)", labels["mounts"], err)
	}
}

func TestNewValidatesNetworkAndNames(t *testing.T) {
	dir := t.TempDir()
	if _, err := New("curious_otter", dir, "opencode", "podman", image.Debian, "bridge"); err == nil {
		t.Fatal("unsupported network mode was accepted")
	}
	if _, err := New("Bad Name", dir, "opencode", "podman", image.Debian, "default"); err == nil {
		t.Fatal("invalid environment name was accepted")
	}
}

func TestStoreSkipsLegacyStateVolumeConfigs(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: dir}
	modern, err := New("curious_otter", t.TempDir(), "opencode", "podman", image.Debian, "default")
	if err != nil {
		t.Fatalf("new modern config: %v", err)
	}
	if err := store.Save(modern); err != nil {
		t.Fatalf("save modern config: %v", err)
	}
	legacy := `{"version":2,"id":"legacy","name":"old","agent":{"type":"opencode"},"sandbox":{"provider":"podman","image":"debian:12-slim","container_name":"opodmancode-old"},"state_volume":"opodmancode-legacy-state","mounts":[]}`
	if err := os.WriteFile(filepath.Join(dir, "old.json"), []byte(legacy), 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}

	configs, err := store.List()
	if err != nil {
		t.Fatalf("list configs: %v", err)
	}
	if len(configs) != 1 || configs[0].Name != "curious_otter" {
		t.Fatalf("listed configs = %+v, want only modern env", configs)
	}
	if _, err := store.Load("old"); !errors.Is(err, ErrLegacy) {
		t.Fatalf("legacy load error = %v, want ErrLegacy", err)
	}
}

func TestUnknownFieldsPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "curious_otter.json")
	seed, err := New("curious_otter", t.TempDir(), "opencode", "podman", image.Debian, "default")
	if err != nil {
		t.Fatalf("new config: %v", err)
	}
	data, err := json.Marshal(seed)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal config: %v", err)
	}
	raw["future_section"] = json.RawMessage(`{"enabled":true}`)
	data, err = json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal with unknown: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	loaded, err := Store{Dir: dir}.Load("curious_otter")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if _, ok := loaded.UnknownFields()["future_section"]; !ok {
		t.Fatal("unknown field was not preserved")
	}
	if err := config.ValidateEnvironmentName(loaded.Name); err != nil {
		t.Fatalf("validate loaded name: %v", err)
	}
}
