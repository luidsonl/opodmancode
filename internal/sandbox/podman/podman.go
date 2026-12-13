// Package podman implements the Podman sandbox provider using argv-only CLI
// commands. It never uses a shell and never manages unowned containers.
package podman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"opodmancode/internal/image"
	"opodmancode/internal/runtime"
	"opodmancode/internal/sandbox"
)

const inspectFormat = "{{json .}}"

// CommandRunner is the narrow CLI surface used by the adapter.
type CommandRunner interface {
	Run(ctx context.Context, options CommandOptions, args ...string) error
	Output(ctx context.Context, args ...string) ([]byte, error)
}

// Adapter implements SandboxProvider for Podman.
type Adapter struct {
	runner CommandRunner
}

// New returns a Podman adapter backed by the real argv-only executor.
func New() Adapter {
	return Adapter{runner: NewExecutor()}
}

func (Adapter) Name() string { return "podman" }

func (Adapter) Capabilities() sandbox.Capabilities {
	return sandbox.Capabilities{
		Agents: []string{"opencode", "claude-code"},
		Images: image.Supported(),
	}
}

func (a Adapter) CheckAvailability(ctx context.Context) error {
	if err := runtime.Detect(ctx).ErrorForActive(runtime.Podman); err != nil {
		return err
	}
	if _, err := a.runner.Output(ctx, "info"); err != nil {
		return fmt.Errorf("podman is installed but not available: %w", err)
	}
	return nil
}

// Create creates a labelled, persistent container. It never passes --rm and
// never treats Podman port publishing as outbound access control. Network mode
// is applied only here and cannot be changed later.
func (a Adapter) Create(ctx context.Context, config sandbox.Config) (sandbox.Sandbox, error) {
	if config.Name == "" {
		return nil, errors.New("sandbox name is required")
	}
	if config.Image == "" {
		return nil, errors.New("sandbox image is required")
	}
	if err := requireOwnershipLabels(config.Labels); err != nil {
		return nil, err
	}
	switch config.Network {
	case "", "default":
	case "host":
		// Host networking lets loopback services such as Chrome DevTools on
		// 127.0.0.1:9222 be reached from inside the sandbox. It is opt-in.
	default:
		return nil, fmt.Errorf("unsupported network mode %q", config.Network)
	}

	args := []string{"create", "--name", config.Name}
	for _, key := range sortedKeys(config.Labels) {
		args = append(args, "--label", key+"="+config.Labels[key])
	}
	for _, mount := range config.Mounts {
		if mount.Mode == "" {
			mount.Mode = sandboxMountReadWrite
		}
		// Private relabelling makes the explicitly authorized host directory
		// readable by the container on SELinux hosts without changing host
		// ownership.
		args = append(args, "--volume", mount.Host+":"+mount.Target+":"+mount.Mode+",Z")
	}
	if config.Network == "host" {
		args = append(args, "--network", "host")
	}
	args = append(args, config.Image, "tail", "-f", "/dev/null")

	out, err := a.runner.Output(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("create sandbox %s: %w", config.Name, err)
	}
	id := strings.TrimSpace(string(out))
	if id == "" {
		return nil, fmt.Errorf("create sandbox %s: podman returned no container id", config.Name)
	}
	info, err := a.inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := verifyOwnershipLabels(info.Labels, config.Labels); err != nil {
		return nil, fmt.Errorf("create sandbox %s: %w: %v", config.Name, sandbox.ErrOwnershipMismatch, err)
	}
	return &container{adapter: a, id: info.ID, name: info.Name, labels: copyLabels(config.Labels)}, nil
}

// Attach inspects a container and returns a handle only when its ownership
// labels match the canonical environment config.
func (a Adapter) Attach(ctx context.Context, id string, expectedLabels map[string]string) (sandbox.Sandbox, error) {
	info, err := a.inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := verifyOwnershipLabels(info.Labels, expectedLabels); err != nil {
		return nil, fmt.Errorf("%w: %s is not the managed container for this environment: %v", sandbox.ErrOwnershipMismatch, id, err)
	}
	return &container{adapter: a, id: info.ID, name: info.Name, labels: copyLabels(info.Labels)}, nil
}

// Remove deletes only a container whose labels match the expected ownership.
func (a Adapter) Remove(ctx context.Context, id string, expectedLabels map[string]string) error {
	if _, err := a.verifyOwned(ctx, id, expectedLabels); err != nil {
		return err
	}
	_, err := a.runner.Output(ctx, "container", "rm", "--force", id)
	if err != nil {
		return fmt.Errorf("remove sandbox %s: %w", id, err)
	}
	return nil
}

const sandboxMountReadWrite = "rw"

type container struct {
	adapter Adapter
	id      string
	name    string
	labels  map[string]string
}

func (c *container) ID() string { return c.id }

func (c *container) Inspect(ctx context.Context) (sandbox.Info, error) {
	if _, err := c.adapter.verifyOwned(ctx, c.id, c.labels); err != nil {
		return sandbox.Info{}, err
	}
	return c.adapter.inspect(ctx, c.id)
}

func (c *container) Start(ctx context.Context) error {
	return c.managedCommand(ctx, "container", "start", c.id)
}

func (c *container) Stop(ctx context.Context) error {
	return c.managedCommand(ctx, "container", "stop", c.id)
}

func (c *container) Restart(ctx context.Context) error {
	return c.managedCommand(ctx, "container", "restart", c.id)
}

func (c *container) Exec(ctx context.Context, command []string, options sandbox.ExecOptions) error {
	if len(command) == 0 {
		return errors.New("exec command is empty")
	}
	if _, err := c.adapter.verifyOwned(ctx, c.id, c.labels); err != nil {
		return err
	}

	args := execArgs(c.id, command, options.WorkingDir, options.Env, options.TTY)
	return c.adapter.runner.Run(ctx, CommandOptions{
		Stdin:  options.Stdin,
		Stdout: options.Stdout,
		Stderr: options.Stderr,
		TTY:    options.TTY,
	}, args...)
}

func (c *container) Shell(ctx context.Context, options sandbox.ShellOptions) error {
	if _, err := c.adapter.verifyOwned(ctx, c.id, c.labels); err != nil {
		return err
	}

	args := execArgs(c.id, []string{"/bin/sh"}, options.WorkingDir, options.Env, options.TTY)
	return c.adapter.runner.Run(ctx, CommandOptions{
		Stdin:  options.Stdin,
		Stdout: options.Stdout,
		Stderr: options.Stderr,
		TTY:    options.TTY,
	}, args...)
}

func (c *container) managedCommand(ctx context.Context, args ...string) error {
	if _, err := c.adapter.verifyOwned(ctx, c.id, c.labels); err != nil {
		return err
	}
	_, err := c.adapter.runner.Output(ctx, args...)
	if err != nil {
		return fmt.Errorf("%s sandbox %s: %w", args[1], c.id, err)
	}
	return nil
}

func execArgs(id string, command []string, workingDir string, env []string, tty bool) []string {
	args := []string{"exec", "--interactive"}
	if tty {
		args = append(args, "--tty")
	}
	if workingDir != "" {
		args = append(args, "--workdir", workingDir)
	}
	for _, value := range env {
		args = append(args, "--env", value)
	}
	args = append(args, id)
	return append(args, command...)
}

type inspectOutput struct {
	ID    string `json:"Id"`
	Name  string `json:"Name"`
	State struct {
		Status string `json:"Status"`
	} `json:"State"`
	Config struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
}

func (a Adapter) inspect(ctx context.Context, id string) (sandbox.Info, error) {
	out, err := a.runner.Output(ctx, "container", "inspect", "--format", inspectFormat, id)
	if err != nil {
		if isPodmanNotFound(err) {
			return sandbox.Info{}, fmt.Errorf("%w: %s", sandbox.ErrNotFound, id)
		}
		return sandbox.Info{}, fmt.Errorf("inspect sandbox %s: %w", id, err)
	}

	payload := strings.TrimSpace(string(out))
	var record inspectOutput
	if err := json.Unmarshal([]byte(payload), &record); err != nil {
		var records []inspectOutput
		if errList := json.Unmarshal([]byte(payload), &records); errList != nil || len(records) == 0 {
			return sandbox.Info{}, fmt.Errorf("inspect sandbox %s: unexpected format %q", id, out)
		}
		record = records[0]
	}
	if record.ID == "" || record.Name == "" || record.State.Status == "" {
		return sandbox.Info{}, fmt.Errorf("inspect sandbox %s: unexpected format %q", id, out)
	}
	labels := record.Config.Labels
	if err := requireOwnershipLabels(labels); err != nil {
		return sandbox.Info{}, fmt.Errorf("%w: %s is not managed by opodmancode", sandbox.ErrNotFound, id)
	}

	return sandbox.Info{
		ID:     record.ID,
		Name:   strings.TrimPrefix(record.Name, "/"),
		Status: mapStatus(record.State.Status),
		Labels: labels,
	}, nil
}

func (a Adapter) verifyOwned(ctx context.Context, id string, expected map[string]string) (map[string]string, error) {
	info, err := a.inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := verifyOwnershipLabels(info.Labels, expected); err != nil {
		return nil, fmt.Errorf("%w: %s has mismatched ownership labels: %v", sandbox.ErrOwnershipMismatch, id, err)
	}
	return info.Labels, nil
}

// verifyOwnershipLabels checks generic ownership and, when provided, every
// label mirrored from the environment config. Extra labels are allowed, but
// any expected mismatch prevents operating on the container.
func verifyOwnershipLabels(labels, expected map[string]string) error {
	if err := requireOwnershipLabels(labels); err != nil {
		return err
	}
	for key, want := range expected {
		if labels[key] != want {
			return fmt.Errorf("ownership label %s does not match environment config", key)
		}
	}
	return nil
}

func requireOwnershipLabels(labels map[string]string) error {
	if labels == nil {
		return errors.New("ownership labels are required")
	}
	for key, want := range map[string]string{"app": "opodmancode", "managed-by": "opodmancode"} {
		if labels[key] != want {
			return fmt.Errorf("missing ownership label %s=%s", key, want)
		}
	}
	for _, key := range []string{"environment-id", "environment-name", "version"} {
		if labels[key] == "" {
			return fmt.Errorf("missing ownership label %s", key)
		}
	}
	return nil
}

func mapStatus(raw string) sandbox.Status {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "running":
		return sandbox.StatusRunning
	case "created", "exited", "stopped", "dead", "paused":
		return sandbox.StatusStopped
	default:
		return sandbox.StatusUnknown
	}
}

func isPodmanNotFound(err error) bool {
	message := strings.ToLower(err.Error())
	for _, needle := range []string{
		"no such object",
		"no such container",
		"no such volume",
		"no container with name or id",
	} {
		if strings.Contains(message, needle) {
			return true
		}
	}
	return false
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func copyLabels(values map[string]string) map[string]string {
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

var (
	_ sandbox.SandboxProvider = Adapter{}
	_ sandbox.Sandbox         = (*container)(nil)
	_ CommandRunner           = Executor{}
)
