// Package environment manages persistent, per-environment configuration and
// lifecycle orchestration through provider-neutral interfaces.
package environment

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"opodmancode/internal/config"
	"opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

// Version is the environment config schema version written by v1. Version 1
// configs are migrated on load; other versions are rejected.
const Version = 2

// legacyVersion is the schema version written before state volumes existed.
const legacyVersion = 1

const (
	MountModeReadWrite = "rw"
	MountModeReadOnly  = "ro"
	NetworkRestricted  = "restricted"
	NetworkOpen        = "open"
)

var (
	// ErrNotFound means the named environment config does not exist.
	ErrNotFound = errors.New("environment not found")
	// ErrDuplicateID means a stable id is already used by another environment.
	ErrDuplicateID = errors.New("duplicate environment id")
)

// AgentConfig records the selected agent and its requested version.
type AgentConfig struct {
	Type    string `json:"type"`
	Version string `json:"version,omitempty"`
}

// SandboxConfig records the immutable provider settings for an environment.
type SandboxConfig struct {
	Provider      string `json:"provider"`
	Image         string `json:"image"`
	ContainerName string `json:"container_name"`
}

// NetworkConfig records per-environment network policy and rules.
type NetworkConfig struct {
	Policy   string                `json:"policy"`
	Services []sandbox.NetworkRule `json:"services,omitempty"`
}

// Config is a versioned per-environment configuration file.
type Config struct {
	Version     int             `json:"version"`
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Agent       AgentConfig     `json:"agent"`
	Sandbox     SandboxConfig   `json:"sandbox"`
	StateVolume string          `json:"state_volume"`
	Packages    []string        `json:"packages,omitempty"`
	Mounts      []sandbox.Mount `json:"mounts,omitempty"`
	Network     NetworkConfig   `json:"network"`

	unknown map[string]json.RawMessage
}

// New builds a validated config with a stable random id.
func New(name, agentName, providerName, imageName string) (*Config, error) {
	id, err := newID()
	if err != nil {
		return nil, err
	}
	if imageName == "" {
		imageName = image.Default()
	}

	cfg := &Config{
		Version:     Version,
		ID:          id,
		Name:        name,
		Agent:       AgentConfig{Type: agentName, Version: "latest"},
		StateVolume: StateVolumeName(id),
		Sandbox: SandboxConfig{
			Provider:      providerName,
			Image:         imageName,
			ContainerName: ContainerName(name),
		},
		Network: NetworkConfig{Policy: NetworkRestricted},
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// ContainerName returns the deterministic managed container name for an env.
func ContainerName(name string) string {
	return "opodmancode-" + name
}

// StateVolumeName returns the deterministic owned volume name for an env id.
func StateVolumeName(id string) string {
	return "opodmancode-" + id + "-state"
}

// Labels are the positive ownership markers applied at creation and checked
// before later lifecycle actions.
func (c Config) Labels() map[string]string {
	return map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   c.ID,
		"environment-name": c.Name,
		"version":          fmt.Sprintf("%d", c.Version),
		"image":            c.Sandbox.Image,
		"state-volume":     c.StateVolume,
	}
}

// SandboxConfig converts the environment settings into provider-neutral input.
func (c Config) SandboxConfig() sandbox.Config {
	return sandbox.Config{
		Name:         c.Sandbox.ContainerName,
		Image:        c.Sandbox.Image,
		Labels:       c.Labels(),
		StateVolume:  c.StateVolume,
		Mounts:       append([]sandbox.Mount(nil), c.Mounts...),
		NetworkRules: append([]sandbox.NetworkRule(nil), c.Network.Services...),
	}
}

// Validate checks schema version, identifiers, and basic policy values.
func (c Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("unsupported environment config version: got %d, want %d", c.Version, Version)
	}
	if err := config.ValidateName("name", c.Name); err != nil {
		return err
	}
	if err := config.ValidateName("id", c.ID); err != nil {
		return err
	}
	if err := config.ValidateName("state_volume", c.StateVolume); err != nil {
		return err
	}
	if want := StateVolumeName(c.ID); c.StateVolume != want {
		return fmt.Errorf("state volume %q does not match environment id (want %s)", c.StateVolume, want)
	}
	if err := config.ValidateName("agent.type", c.Agent.Type); err != nil {
		return err
	}
	if err := config.ValidateName("sandbox.provider", c.Sandbox.Provider); err != nil {
		return err
	}
	if err := config.ValidateName("sandbox.container_name", c.Sandbox.ContainerName); err != nil {
		return err
	}
	if err := image.Validate(c.Sandbox.Image); err != nil {
		return err
	}
	seenPackages := make(map[string]bool, len(c.Packages))
	for _, pkg := range c.Packages {
		if err := config.ValidateName("package", pkg); err != nil {
			return err
		}
		if strings.HasPrefix(pkg, "-") {
			return fmt.Errorf("package %q must not start with a dash", pkg)
		}
		for _, r := range pkg {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || strings.ContainsRune("._+-", r) {
				continue
			}
			return fmt.Errorf("package %q contains invalid characters", pkg)
		}
		if seenPackages[pkg] {
			return fmt.Errorf("duplicate package %q", pkg)
		}
		seenPackages[pkg] = true
	}
	for _, mount := range c.Mounts {
		if mount.Host == "" || !filepath.IsAbs(mount.Host) {
			return fmt.Errorf("mount host must be an absolute path: %q", mount.Host)
		}
		if mount.Target == "" || !strings.HasPrefix(mount.Target, "/") {
			return fmt.Errorf("mount target must be an absolute path: %q", mount.Target)
		}
		if mount.Mode != MountModeReadWrite && mount.Mode != MountModeReadOnly {
			return fmt.Errorf("unsupported mount mode %q", mount.Mode)
		}
	}
	switch c.Network.Policy {
	case NetworkRestricted, NetworkOpen:
	default:
		return fmt.Errorf("unsupported network policy %q", c.Network.Policy)
	}
	for _, rule := range c.Network.Services {
		if config.ValidateName("network service", rule.Name) != nil {
			return fmt.Errorf("invalid network service name %q", rule.Name)
		}
		if rule.Host == "" {
			return errors.New("network service host is required")
		}
		if rule.Port < 1 || rule.Port > 65535 {
			return fmt.Errorf("invalid network service port %d", rule.Port)
		}
		if rule.Protocol != "tcp" && rule.Protocol != "udp" {
			return fmt.Errorf("unsupported network protocol %q", rule.Protocol)
		}
	}
	return nil
}

// UnknownFields returns preserved fields from a future config version.
func (c Config) UnknownFields() map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(c.unknown))
	for key, value := range c.unknown {
		out[key] = value
	}
	return out
}

func (c *Config) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	type plain Config
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	*c = Config(decoded)
	// Version 1 configs predate state volumes. Migrate them deterministically
	// from the stable id; no other schema version is accepted.
	if c.Version == legacyVersion {
		c.Version = Version
		if c.StateVolume == "" {
			c.StateVolume = StateVolumeName(c.ID)
		}
	}
	c.unknown = make(map[string]json.RawMessage)
	known := map[string]bool{
		"version": true, "id": true, "name": true, "agent": true,
		"sandbox": true, "state_volume": true, "packages": true, "mounts": true, "network": true,
	}
	for key, value := range raw {
		if !known[key] {
			c.unknown[key] = value
		}
	}
	return nil
}

func (c Config) MarshalJSON() ([]byte, error) {
	type plain Config
	encoded, err := json.Marshal(plain(c))
	if err != nil {
		return nil, err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	for key, value := range c.unknown {
		fields[key] = value
	}
	return json.Marshal(fields)
}

func newID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate environment id: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// Store reads and writes one JSON file per environment.
type Store struct {
	Dir string
}

// Path returns the config file path for an environment name.
func (s Store) Path(name string) (string, error) {
	if err := config.ValidateName("environment", name); err != nil {
		return "", err
	}
	return filepath.Join(s.Dir, name+".json"), nil
}

// Load reads and validates one environment config.
func (s Store) Load(name string) (*Config, error) {
	path, err := s.Path(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	if err != nil {
		return nil, fmt.Errorf("read environment %s: %w", name, err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse environment %s: %w", name, err)
	}
	if cfg.Name != name {
		return nil, fmt.Errorf("environment name mismatch: file %s contains %q", name, cfg.Name)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate environment %s: %w", name, err)
	}
	return &cfg, nil
}

// Save atomically writes one environment config.
func (s Store) Save(cfg *Config) error {
	if cfg == nil {
		return errors.New("environment config is nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate environment: %w", err)
	}
	path, err := s.Path(cfg.Name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return fmt.Errorf("create environments directory: %w", err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode environment: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(s.Dir, ".environment-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary environment config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("set environment config permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary environment config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary environment config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary environment config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace environment config: %w", err)
	}
	return nil
}

// List returns all environment configs in stable name order.
func (s Store) List() ([]*Config, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list environments: %w", err)
	}

	configs := make([]*Config, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		cfg, err := s.Load(name)
		if err != nil {
			return nil, err
		}
		configs = append(configs, cfg)
	}
	sort.Slice(configs, func(i, j int) bool { return configs[i].Name < configs[j].Name })
	return configs, nil
}

// Delete removes one environment config.
func (s Store) Delete(name string) error {
	path, err := s.Path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	} else if err != nil {
		return fmt.Errorf("remove environment %s: %w", name, err)
	}
	return nil
}

// EnsureUniqueID rejects an id already used by another environment file.
func (s Store) EnsureUniqueID(id, exceptName string) error {
	configs, err := s.List()
	if err != nil {
		return err
	}
	for _, cfg := range configs {
		if cfg.ID == id && cfg.Name != exceptName {
			return fmt.Errorf("%w: %s", ErrDuplicateID, id)
		}
	}
	return nil
}
