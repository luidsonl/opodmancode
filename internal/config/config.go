// Package config stores versioned CLI configuration under the user's config
// directory. It has no dependency on agents or sandbox providers.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Version is the only config schema version supported by v1.
const Version = 1

var (
	// ErrNotInitialized means the global config file does not exist yet.
	ErrNotInitialized = errors.New("global config not initialized")
	// ErrNoActiveEnvironment means no default environment is selected.
	ErrNoActiveEnvironment = errors.New("no active environment selected")
	// ErrUnsupportedVersion means the file was written by an incompatible version.
	ErrUnsupportedVersion = errors.New("unsupported config version")
)

// Config is the global configuration file schema.
type Config struct {
	Version            int    `json:"version"`
	DefaultEnvironment string `json:"default_environment,omitempty"`

	unknown map[string]json.RawMessage
}

// New returns a valid, empty global config.
func New() *Config {
	return &Config{Version: Version}
}

// DefaultDir returns ~/.config/opodmancode.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config", "opodmancode"), nil
}

// DefaultPath returns ~/.config/opodmancode/config.json.
func DefaultPath() (string, error) {
	dir, err := DefaultDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads and validates a global config file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotInitialized
	}
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config %s: %w", path, err)
	}
	return &cfg, nil
}

// Save validates and atomically writes a global config file.
func Save(path string, cfg *Config) error {
	if cfg == nil {
		return errors.New("config is nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("set config permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temporary config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

// Validate checks schema version and identifier safety.
func (c Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("%w: got %d, want %d", ErrUnsupportedVersion, c.Version, Version)
	}
	if c.DefaultEnvironment != "" {
		return validateName("default_environment", c.DefaultEnvironment)
	}
	return nil
}

// ActiveEnvironment returns the globally selected environment name.
func (c Config) ActiveEnvironment() (string, error) {
	if c.DefaultEnvironment == "" {
		return "", ErrNoActiveEnvironment
	}
	return c.DefaultEnvironment, nil
}

// SetActiveEnvironment changes the globally selected environment.
func (c *Config) SetActiveEnvironment(name string) error {
	if err := validateName("environment", name); err != nil {
		return err
	}
	c.DefaultEnvironment = name
	return nil
}

// ClearActiveEnvironment removes the global selection.
func (c *Config) ClearActiveEnvironment() {
	c.DefaultEnvironment = ""
}

// UnknownFields returns a copy of preserved fields from a future config version.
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

	c.Version = decoded.Version
	c.DefaultEnvironment = decoded.DefaultEnvironment
	c.unknown = make(map[string]json.RawMessage)
	for key, value := range raw {
		switch key {
		case "version", "default_environment":
			continue
		default:
			c.unknown[key] = value
		}
	}
	return nil
}

func (c Config) MarshalJSON() ([]byte, error) {
	fields := make(map[string]json.RawMessage, len(c.unknown)+2)
	for key, value := range c.unknown {
		fields[key] = value
	}

	version, err := json.Marshal(c.Version)
	if err != nil {
		return nil, err
	}
	fields["version"] = version

	if c.DefaultEnvironment != "" {
		name, err := json.Marshal(c.DefaultEnvironment)
		if err != nil {
			return nil, err
		}
		fields["default_environment"] = name
	}

	return json.Marshal(fields)
}

// ValidateName checks that a value is a safe, simple identifier.
func ValidateName(field, value string) error {
	return validateName(field, value)
}

func validateName(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	if len(value) > 64 {
		return fmt.Errorf("%s must be 64 characters or fewer", field)
	}
	if value == "." || value == ".." || strings.ContainsAny(value, `/\\`) {
		return fmt.Errorf("%s must be a simple name", field)
	}
	for _, r := range value {
		if r <= ' ' || r == 0x7f {
			return fmt.Errorf("%s contains invalid characters", field)
		}
	}
	return nil
}
