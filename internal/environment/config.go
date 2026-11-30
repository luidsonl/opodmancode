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
	"opodmancode/internal/volumes"
)

// Version is the environment config schema written by v1. State-volume configs
// are legacy and are skipped rather than migrated.
const Version = 3

var (
	// ErrNotFound means the named environment config does not exist.
	ErrNotFound = errors.New("environment not found")
	// ErrLegacy means the file uses the superseded state-volume schema.
	ErrLegacy = errors.New("legacy state-volume environment")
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
	Network       string `json:"network"`
}

// Config is a versioned per-environment configuration file. It is the canonical
// record of the directory the environment can access, its name, and its
// creation metadata.
type Config struct {
	Version   int           `json:"version"`
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Directory string        `json:"directory"`
	Mount     sandbox.Mount `json:"mount"`
	Agent     AgentConfig   `json:"agent"`
	Sandbox   SandboxConfig `json:"sandbox"`

	legacy  bool
	unknown map[string]json.RawMessage
}

// New builds a validated config with a stable random id and one /workspace bind.
func New(name, directory, agentName, providerName, imageName, networkMode string) (*Config, error) {
	id, err := newID()
	if err != nil {
		return nil, err
	}
	if imageName == "" {
		imageName = image.Default()
	}
	if networkMode == "" {
		networkMode = "default"
	}
	cfg := &Config{
		Version:   Version,
		ID:        id,
		Name:      name,
		Directory: directory,
		Mount:     volumes.NewMount(directory),
		Agent:     AgentConfig{Type: agentName, Version: "latest"},
		Sandbox: SandboxConfig{
			Provider:      providerName,
			Image:         imageName,
			ContainerName: ContainerName(name),
			Network:       networkMode,
		},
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

// Labels mirror the environment identity and metadata onto the managed
// container for ownership checks and inspection.
func (c Config) Labels() map[string]string {
	mounts, err := json.Marshal([]sandbox.Mount{c.Mount})
	if err != nil {
		mounts = []byte("[]")
	}
	return map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   c.ID,
		"environment-name": c.Name,
		"version":          fmt.Sprintf("%d", c.Version),
		"directory":        c.Directory,
		"workspace":        volumes.WorkspaceRoot,
		"mounts":           string(mounts),
		"agent":            c.Agent.Type,
		"provider":         c.Sandbox.Provider,
		"image":            c.Sandbox.Image,
		"network":          c.Sandbox.Network,
	}
}

// SandboxConfig converts the environment settings into provider-neutral input.
func (c Config) SandboxConfig() sandbox.Config {
	return sandbox.Config{
		Name:    c.Sandbox.ContainerName,
		Image:   c.Sandbox.Image,
		Labels:  c.Labels(),
		Mounts:  []sandbox.Mount{c.Mount},
		Network: c.Sandbox.Network,
	}
}

// Covers reports whether this environment can be used from target.
func (c Config) Covers(target string) bool {
	return volumes.Covers(c.Directory, target)
}

// WorkDir maps target into this environment's /workspace mount.
func (c Config) WorkDir(target string) (string, error) {
	return volumes.WorkDir(c.Directory, target)
}

// Validate checks schema version, identifiers, directory, mount, and metadata.
func (c Config) Validate() error {
	if c.legacy {
		return fmt.Errorf("%w: %s", ErrLegacy, c.Name)
	}
	if c.Version != Version {
		return fmt.Errorf("unsupported environment config version: got %d, want %d", c.Version, Version)
	}
	if err := config.ValidateEnvironmentName(c.Name); err != nil {
		return fmt.Errorf("name: %w", err)
	}
	if err := config.ValidateName("id", c.ID); err != nil {
		return err
	}
	if err := volumes.ValidateStoredDirectory(c.Directory); err != nil {
		return fmt.Errorf("directory: %w", err)
	}
	if err := volumes.ValidateMount(c.Mount); err != nil {
		return err
	}
	if c.Mount.Host != c.Directory {
		return fmt.Errorf("mount host %q does not match environment directory %q", c.Mount.Host, c.Directory)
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
	if want := ContainerName(c.Name); c.Sandbox.ContainerName != want {
		return fmt.Errorf("container name %q does not match environment name (want %s)", c.Sandbox.ContainerName, want)
	}
	if err := image.Validate(c.Sandbox.Image); err != nil {
		return err
	}
	return config.ValidateNetwork(c.Sandbox.Network)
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

	c.unknown = make(map[string]json.RawMessage)
	known := map[string]bool{
		"version": true, "id": true, "name": true, "directory": true,
		"mount": true, "agent": true, "sandbox": true,
	}
	for key, value := range raw {
		if !known[key] {
			c.unknown[key] = value
		}
	}
	if decoded.Version != Version {
		c.legacy = true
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
	if err := config.ValidateEnvironmentName(name); err != nil {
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

// List returns all active environment configs in stable name order. Legacy
// state-volume configs are skipped rather than silently migrated.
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
		if errors.Is(err, ErrLegacy) {
			continue
		}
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

// Names returns all environment names present in the store, including legacy
// configs. Legacy names are included so callers never generate or reuse a name
// that would overwrite an untouched legacy state-volume environment.
func (s Store) Names() (map[string]bool, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list environments: %w", err)
	}
	names := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		if err := config.ValidateName("name", name); err != nil {
			continue
		}
		names[name] = true
	}
	return names, nil
}
