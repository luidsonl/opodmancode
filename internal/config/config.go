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

	"opodmancode/internal/image"
)

// Version is the global config schema written by v1. Version 1 configs are
// migrated on load; other versions are rejected.
const Version = 2

// Clipboard settings control host clipboard forwarding (ADR-0012, ADR-0013).
const (
	ClipboardOn  = "on"
	ClipboardOff = "off"
)

var (
	// ErrNotInitialized means the global config file does not exist yet.
	ErrNotInitialized = errors.New("global config not initialized")
	// ErrNoDirectoryEnvironment means a canonical directory has no stored default.
	ErrNoDirectoryEnvironment = errors.New("no environment selected for directory")
	// ErrUnsupportedVersion means the file was written by an incompatible version.
	ErrUnsupportedVersion = errors.New("unsupported config version")
)

// Defaults are creation-time preferences. Provider is the global active
// provider (ADR-0010); agent, image, and network pre-fill creation prompts.
type Defaults struct {
	Provider string `json:"provider"`
	Agent    string `json:"agent"`
	Image    string `json:"image"`
	Network  string `json:"network"`
}

// GitConfig holds git identity applied inside sandboxes when configured.
type GitConfig struct {
	UserName  string `json:"user_name,omitempty"`
	UserEmail string `json:"user_email,omitempty"`
}

// IsZero reports whether no git identity is configured.
func (g GitConfig) IsZero() bool {
	return g.UserName == "" && g.UserEmail == ""
}

// Config is the global configuration file schema. Clipboard is the host
// clipboard preference ("on"/"off"), StopOnExit controls whether launch/shell/exec
// stop the sandbox after exit ("on"/"off"), and DirectoryEnvironments is keyed by
// canonical absolute host paths with environment names as values.
type Config struct {
	Version               int               `json:"version"`
	Defaults              Defaults          `json:"defaults"`
	Clipboard             string            `json:"clipboard,omitempty"`
	StopOnExit            string            `json:"stop_on_exit,omitempty"`
	Git                   GitConfig         `json:"git,omitempty"`
	DirectoryEnvironments map[string]string `json:"directory_environments,omitempty"`

	unknown map[string]json.RawMessage
}

// New returns a valid global config with documented defaults. Provider defaults to
// podman as a concrete fallback; loadGlobalConfig resolves auto for fresh configs.
func New() *Config {
	return &Config{
		Version: Version,
		Defaults: Defaults{
			Provider: "podman",
			Agent:    "opencode",
			Image:    image.Default(),
			Network:  "default",
		},
		Clipboard:             ClipboardOn,
		StopOnExit:            "off",
		DirectoryEnvironments: make(map[string]string),
	}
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

// Load reads, migrates, and validates a global config file.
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

// Validate checks schema version, defaults, and directory pointers.
func (c Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("%w: got %d, want %d", ErrUnsupportedVersion, c.Version, Version)
	}
	if err := validateName("defaults.provider", c.Defaults.Provider); err != nil {
		return err
	}
	switch c.Defaults.Provider {
	case "podman", "docker":
	default:
		return fmt.Errorf("unsupported default provider %q", c.Defaults.Provider)
	}
	if err := validateName("defaults.agent", c.Defaults.Agent); err != nil {
		return err
	}
	switch c.Defaults.Agent {
	case "opencode", "claude-code":
	default:
		return fmt.Errorf("unsupported default agent %q", c.Defaults.Agent)
	}
	if err := image.Validate(c.Defaults.Image); err != nil {
		return fmt.Errorf("defaults.image: %w", err)
	}
	if err := ValidateNetwork(c.Defaults.Network); err != nil {
		return fmt.Errorf("defaults.network: %w", err)
	}
	if err := ValidateClipboard(c.Clipboard); err != nil {
		return fmt.Errorf("clipboard: %w", err)
	}
	if err := ValidateStopOnExit(c.StopOnExit); err != nil {
		return fmt.Errorf("stop_on_exit: %w", err)
	}
	if err := ValidateGitConfig(c.Git); err != nil {
		return fmt.Errorf("git: %w", err)
	}
	for dir, name := range c.DirectoryEnvironments {
		if err := ValidateDirectoryKey(dir); err != nil {
			return fmt.Errorf("directory_environments key: %w", err)
		}
		if err := ValidateEnvironmentName(name); err != nil {
			return fmt.Errorf("directory_environments[%q]: %w", dir, err)
		}
	}
	return nil
}

// ValidateNetwork checks the only creation-time network modes in v1.
func ValidateNetwork(mode string) error {
	if mode != "default" && mode != "host" {
		return fmt.Errorf("unsupported network mode %q; supported: default, host", mode)
	}
	return nil
}

// ValidateClipboard checks the host clipboard setting. An empty value means
// the documented default ("on") so older configs remain valid.
func ValidateClipboard(value string) error {
	switch value {
	case "", ClipboardOn, ClipboardOff:
		return nil
	default:
		return fmt.Errorf("unsupported clipboard setting %q; supported: on, off", value)
	}
}

// ValidateStopOnExit checks the stop-on-exit setting. An empty value means the
// documented default ("off") so older configs remain valid.
func ValidateStopOnExit(value string) error {
	switch value {
	case "", "on", "off":
		return nil
	default:
		return fmt.Errorf("unsupported stop-on-exit setting %q; supported: on, off", value)
	}
}

// ValidateGitConfig checks optional git identity fields.
func ValidateGitConfig(git GitConfig) error {
	if err := validateGitValue("user.name", git.UserName); err != nil {
		return err
	}
	if err := validateGitValue("user.email", git.UserEmail); err != nil {
		return err
	}
	return nil
}

func validateGitValue(field, value string) error {
	if value == "" {
		return nil
	}
	if len(value) > 256 {
		return fmt.Errorf("%s is too long", field)
	}
	if strings.ContainsAny(value, "\r\n\x00") {
		return fmt.Errorf("%s contains invalid control characters", field)
	}
	return nil
}

// ValidateDirectoryKey checks a canonical absolute path used as a config key.
func ValidateDirectoryKey(value string) error {
	if !filepath.IsAbs(value) || filepath.Clean(value) != value {
		return fmt.Errorf("directory %q must be a clean absolute path", value)
	}
	if strings.ContainsRune(value, 0) {
		return fmt.Errorf("directory %q contains invalid characters", value)
	}
	for _, part := range strings.Split(filepath.ToSlash(value), "/") {
		if part == ".." {
			return fmt.Errorf("directory %q contains parent traversal", value)
		}
	}
	return nil
}

// ValidateEnvironmentName checks names safe for config files and container
// suffixes. Docker-style adjective_animal names are allowed.
func ValidateEnvironmentName(name string) error {
	if name == "" {
		return errors.New("environment name must not be empty")
	}
	if len(name) > 64 {
		return errors.New("environment name must be 64 characters or fewer")
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '_' || r == '-':
			if i == 0 || i == len(name)-1 {
				return fmt.Errorf("environment name %q must start and end with a letter or digit", name)
			}
		default:
			return fmt.Errorf("environment name %q allows only lowercase letters, digits, '_' and '-'", name)
		}
	}
	return nil
}

// SetDefaults updates validated global defaults.
func (c *Config) SetDefaults(defaults Defaults) error {
	candidate := *c
	candidate.Defaults = defaults
	if err := candidate.Validate(); err != nil {
		return err
	}
	c.Defaults = defaults
	return nil
}

// SetClipboard updates the validated global clipboard setting.
func (c *Config) SetClipboard(value string) error {
	if err := ValidateClipboard(value); err != nil {
		return err
	}
	if value == "" {
		value = ClipboardOn
	}
	c.Clipboard = value
	return nil
}

// ClipboardEnabled reports whether host clipboard forwarding is enabled.
func (c Config) ClipboardEnabled() bool {
	return c.Clipboard != ClipboardOff
}

// SetStopOnExit updates the validated global stop-on-exit setting.
func (c *Config) SetStopOnExit(value string) error {
	if err := ValidateStopOnExit(value); err != nil {
		return err
	}
	if value == "" {
		value = "off"
	}
	c.StopOnExit = value
	return nil
}

// StopOnExitEnabled reports whether sandboxes should be stopped after exit.
func (c Config) StopOnExitEnabled() bool {
	return c.StopOnExit == "on"
}

// SetGit updates the validated global git identity.
func (c *Config) SetGit(git GitConfig) error {
	candidate := *c
	candidate.Git = git
	if err := candidate.Validate(); err != nil {
		return err
	}
	c.Git = git
	return nil
}

// SetDirectoryEnvironment records the last-used/selected environment for a
// canonical directory.
func (c *Config) SetDirectoryEnvironment(dir, name string) error {
	if err := ValidateDirectoryKey(dir); err != nil {
		return err
	}
	if err := ValidateEnvironmentName(name); err != nil {
		return err
	}
	if c.DirectoryEnvironments == nil {
		c.DirectoryEnvironments = make(map[string]string)
	}
	c.DirectoryEnvironments[dir] = name
	return nil
}

// DirectoryEnvironment returns the stored environment for a canonical dir.
func (c Config) DirectoryEnvironment(dir string) (string, error) {
	name, ok := c.DirectoryEnvironments[dir]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrNoDirectoryEnvironment, dir)
	}
	return name, nil
}

// ClearDirectoryEnvironment removes one directory pointer.
func (c *Config) ClearDirectoryEnvironment(dir string) {
	delete(c.DirectoryEnvironments, dir)
}

// ClearEnvironmentReferences removes every pointer that names the environment.
// It returns the number of removed pointers.
func (c *Config) ClearEnvironmentReferences(name string) int {
	removed := 0
	for dir, selected := range c.DirectoryEnvironments {
		if selected == name {
			delete(c.DirectoryEnvironments, dir)
			removed++
		}
	}
	return removed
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
	*c = Config(decoded)

	legacy := decoded.Version == 1
	if legacy {
		// A v1 global active environment cannot be mapped to a directory
		// safely. Preserve the field as unknown and start with clean defaults.
		fresh := New()
		c.Defaults = fresh.Defaults
		c.DirectoryEnvironments = fresh.DirectoryEnvironments
		c.Version = Version
	}
	if c.DirectoryEnvironments == nil {
		c.DirectoryEnvironments = make(map[string]string)
	}
	if c.Defaults.Provider == "" {
		c.Defaults.Provider = "podman"
	}
	if c.Defaults.Agent == "" {
		c.Defaults.Agent = "opencode"
	}
	if c.Defaults.Image == "" {
		c.Defaults.Image = image.Default()
	}
	if c.Defaults.Network == "" {
		c.Defaults.Network = "default"
	}
	if c.Clipboard == "" {
		c.Clipboard = ClipboardOn
	}
	if c.StopOnExit == "" {
		c.StopOnExit = "off"
	}

	c.unknown = make(map[string]json.RawMessage)
	known := map[string]bool{
		"version": true, "defaults": true, "clipboard": true, "stop_on_exit": true, "git": true, "directory_environments": true,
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

// ValidateName checks that a generic identifier is non-empty and safe.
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
