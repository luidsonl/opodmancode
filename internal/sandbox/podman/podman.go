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

const (
	inspectFormat       = `{{.Id}}\t{{.Name}}\t{{.State.Status}}\t{{json .Config.Labels}}`
	volumeInspectFormat = `{{json .Labels}}`
	stateMountPath      = "/state"
)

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
		Agents: []string{"opencode"},
		Images: image.Supported(),
	}
}

func (Adapter) CheckAvailability(ctx context.Context) error {
	return runtime.Detect(ctx).Error()
}

// Create creates a labelled, persistent container. It never passes --rm and
// never treats Podman port publishing as outbound access control.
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
	if config.StateVolume != "" {
		if err := a.EnsureVolume(ctx, config.StateVolume, config.Labels); err != nil {
			return nil, fmt.Errorf("ensure state volume %s: %w", config.StateVolume, err)
		}
	}

	args := []string{"create", "--name", config.Name}
	for _, key := range sortedKeys(config.Labels) {
		args = append(args, "--label", key+"="+config.Labels[key])
	}
	for _, mount := range config.Mounts {
		if mount.Mode == "" {
			mount.Mode = sandboxMountReadWrite
		}
		// Private relabelling makes explicitly authorized host directories
		// readable by the container on SELinux hosts without changing host
		// ownership. The same option keeps state usable after recreation.
		args = append(args, "--volume", mount.Host+":"+mount.Target+":"+mount.Mode+",Z")
	}
	if config.StateVolume != "" {
		args = append(args, "--volume", config.StateVolume+":"+stateMountPath+":"+sandboxMountReadWrite+",Z")
	}
	// Network rules remain per-environment policy records. Podman -p is
	// inbound publishing and is deliberately not used as outbound control.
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
	return &container{adapter: a, id: info.ID, name: info.Name, labels: copyLabels(config.Labels)}, nil
}

// Attach inspects a container and returns a handle only when ownership labels
// positively identify it as managed by this application.
func (a Adapter) Attach(ctx context.Context, id string) (sandbox.Sandbox, error) {
	info, err := a.inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	return &container{adapter: a, id: info.ID, name: info.Name, labels: copyLabels(info.Labels)}, nil
}

// Remove deletes only a container whose labels match the expected ownership.
func (a Adapter) Remove(ctx context.Context, id string) error {
	labels, err := a.verifyOwned(ctx, id, nil)
	if err != nil {
		return err
	}
	_ = labels
	_, err = a.runner.Output(ctx, "container", "rm", "--force", id)
	if err != nil {
		return fmt.Errorf("remove sandbox %s: %w", id, err)
	}
	return nil
}

// EnsureVolume creates an owned named volume when absent and refuses to adopt
// an unlabelled or foreign volume.
func (a Adapter) EnsureVolume(ctx context.Context, name string, labels map[string]string) error {
	if name == "" {
		return errors.New("state volume name is required")
	}
	if err := requireOwnershipLabels(labels); err != nil {
		return err
	}
	if got := labels["state-volume"]; got != "" && got != name {
		return fmt.Errorf("state volume label %q does not match volume %q", got, name)
	}

	existing, err := a.inspectVolume(ctx, name)
	if err == nil {
		if err := requireOwnershipLabels(existing); err != nil {
			return fmt.Errorf("volume %s is not owned by opodmancode: %w", name, err)
		}
		if existing["environment-id"] != labels["environment-id"] {
			return fmt.Errorf("volume %s belongs to a different environment", name)
		}
		return nil
	}
	if !errors.Is(err, sandbox.ErrNotFound) {
		return err
	}

	args := []string{"volume", "create"}
	for _, key := range sortedKeys(labels) {
		args = append(args, "--label", key+"="+labels[key])
	}
	args = append(args, name)
	if _, err := a.runner.Output(ctx, args...); err != nil {
		return fmt.Errorf("create volume %s: %w", name, err)
	}
	return nil
}

// RemoveVolume deletes only an owned named volume. An absent volume is a no-op.
func (a Adapter) RemoveVolume(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("state volume name is required")
	}
	labels, err := a.inspectVolume(ctx, name)
	if errors.Is(err, sandbox.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := requireOwnershipLabels(labels); err != nil {
		return fmt.Errorf("volume %s is not owned by opodmancode: %w", name, err)
	}
	if _, err := a.runner.Output(ctx, "volume", "rm", name); err != nil {
		return fmt.Errorf("remove volume %s: %w", name, err)
	}
	return nil
}

func (a Adapter) inspectVolume(ctx context.Context, name string) (map[string]string, error) {
	out, err := a.runner.Output(ctx, "volume", "inspect", "--format", volumeInspectFormat, name)
	if err != nil {
		if isPodmanNotFound(err) {
			return nil, fmt.Errorf("%w: volume %s", sandbox.ErrNotFound, name)
		}
		return nil, fmt.Errorf("inspect volume %s: %w", name, err)
	}
	var labels map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &labels); err != nil {
		return nil, fmt.Errorf("parse labels for volume %s: %w", name, err)
	}
	return labels, nil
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

func (a Adapter) inspect(ctx context.Context, id string) (sandbox.Info, error) {
	out, err := a.runner.Output(ctx, "container", "inspect", "--format", inspectFormat, id)
	if err != nil {
		if isPodmanNotFound(err) {
			return sandbox.Info{}, fmt.Errorf("%w: %s", sandbox.ErrNotFound, id)
		}
		return sandbox.Info{}, fmt.Errorf("inspect sandbox %s: %w", id, err)
	}

	fields := strings.Split(strings.TrimSpace(string(out)), "\t")
	if len(fields) != 4 {
		return sandbox.Info{}, fmt.Errorf("inspect sandbox %s: unexpected format %q", id, out)
	}
	var labels map[string]string
	if err := json.Unmarshal([]byte(fields[3]), &labels); err != nil {
		return sandbox.Info{}, fmt.Errorf("parse sandbox labels for %s: %w", id, err)
	}
	if err := requireOwnershipLabels(labels); err != nil {
		return sandbox.Info{}, fmt.Errorf("%w: %s is not managed by opodmancode", sandbox.ErrNotFound, id)
	}

	return sandbox.Info{
		ID:     fields[0],
		Name:   strings.TrimPrefix(fields[1], "/"),
		Status: mapStatus(fields[2]),
		Labels: labels,
	}, nil
}

func (a Adapter) verifyOwned(ctx context.Context, id string, expected map[string]string) (map[string]string, error) {
	info, err := a.inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	if expected == nil {
		return info.Labels, nil
	}
	for _, key := range []string{"environment-id", "environment-name"} {
		if info.Labels[key] != expected[key] {
			return nil, fmt.Errorf("%w: %s has mismatched ownership labels", sandbox.ErrNotFound, id)
		}
	}
	return info.Labels, nil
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
