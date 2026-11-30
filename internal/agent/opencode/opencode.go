// Package opencode implements the OpenCode agent adapter. All installation,
// configuration, and launch work happens inside a sandbox through the Sandbox
// handle; this adapter never installs software on the host.
package opencode

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"opodmancode/internal/agent"
	imagepkg "opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

const (
	containerHome = "/root"
	binDir        = containerHome + "/.opencode/bin"
	binaryPath    = binDir + "/opencode"
	configDir     = containerHome + "/.config/opencode"
	cacheDir      = containerHome + "/.cache"
	dataDir       = containerHome + "/.local/share"
	toolsBinDir   = "/usr/local/bin"
	installerPath = "/tmp/opencode-install.sh"
	installerURL  = "https://opencode.ai/v2/install"
)

// Adapter declares OpenCode compatibility and owns distro-specific setup.
type Adapter struct{}

// New returns an OpenCode adapter instance.
func New() Adapter { return Adapter{} }

func (Adapter) Name() string { return "opencode" }

func (Adapter) Capabilities() agent.Capabilities {
	return agent.Capabilities{
		Providers: []string{"podman", "docker"},
		Images:    imagepkg.Supported(),
	}
}

// CheckAvailability is a no-op: no OpenCode software is required on the host.
func (Adapter) CheckAvailability(context.Context) error { return nil }

// Environment returns container-local paths used by every process started for
// this environment. Nothing is written to the host.
func (Adapter) Environment() []string {
	return []string{
		"HOME=" + containerHome,
		"XDG_CONFIG_HOME=" + containerHome + "/.config",
		"XDG_CACHE_HOME=" + cacheDir,
		"XDG_DATA_HOME=" + dataDir,
		"PATH=" + strings.Join([]string{
			binDir,
			toolsBinDir,
			"/usr/local/sbin",
			"/usr/local/bin",
			"/usr/sbin",
			"/usr/bin",
			"/sbin",
			"/bin",
		}, ":"),
	}
}

// Install installs OpenCode inside the sandbox when it is not already present.
// All state lives in the container writable layer and survives stop/start.
func (a Adapter) Install(ctx context.Context, target sandbox.Sandbox) error {
	if err := a.prepare(ctx, target); err != nil {
		return err
	}
	if _, err := a.Version(ctx, target); err == nil {
		return nil
	}

	imageName, err := sandboxImage(ctx, target)
	if err != nil {
		return err
	}
	var prepare [][]string
	switch imageName {
	case imagepkg.Debian:
		prepare = [][]string{
			{"apt-get", "update"},
			{"apt-get", "install", "-y", "--no-install-recommends", "ca-certificates", "curl", "bash"},
		}
	case imagepkg.Alpine:
		prepare = [][]string{
			{"apk", "add", "--no-cache", "ca-certificates", "curl", "bash"},
		}
	default:
		return fmt.Errorf("no OpenCode install steps for image %q", imageName)
	}
	for _, command := range prepare {
		if err := a.run(ctx, target, command); err != nil {
			return err
		}
	}
	if err := a.run(ctx, target, []string{"curl", "-fsSL", installerURL, "-o", installerPath}); err != nil {
		return err
	}
	if err := a.run(ctx, target, []string{"bash", installerPath, "--no-modify-path"}); err != nil {
		return err
	}
	if _, err := a.Version(ctx, target); err != nil {
		return fmt.Errorf("verify OpenCode install: %w", err)
	}
	return nil
}

// Configure prepares the container-local config directory. v1 has no agent
// settings schema, so arbitrary settings fail explicitly instead of being
// silently ignored.
func (a Adapter) Configure(ctx context.Context, target sandbox.Sandbox, config agent.Config) error {
	if len(config.Settings) != 0 {
		return errors.New("OpenCode settings are not supported in v1")
	}
	return a.prepare(ctx, target)
}

// Launch runs the installed OpenCode binary with forwarded stdio and TTY. The
// core supplies the mapped working directory; when absent, no --workdir is
// passed so the container's own default applies.
func (a Adapter) Launch(ctx context.Context, target sandbox.Sandbox, options agent.LaunchOptions) error {
	command := append([]string{binaryPath}, options.Args...)
	return target.Exec(ctx, command, a.execOptions(sandbox.ExecOptions{
		WorkingDir: options.WorkingDir,
		TTY:        options.TTY,
		Stdin:      options.Stdin,
		Stdout:     options.Stdout,
		Stderr:     options.Stderr,
	}))
}

// Version verifies the in-sandbox binary and returns its reported version.
func (a Adapter) Version(ctx context.Context, target sandbox.Sandbox) (string, error) {
	var stdout, stderr bytes.Buffer
	err := target.Exec(ctx, []string{binaryPath, "--version"}, a.execOptions(sandbox.ExecOptions{
		Stdout: &stdout,
		Stderr: &stderr,
	}))
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			return "", fmt.Errorf("check OpenCode version: %w", err)
		}
		return "", fmt.Errorf("check OpenCode version: %w: %s", err, detail)
	}
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		return "", errors.New("OpenCode version output is empty")
	}
	return version, nil
}

func (a Adapter) prepare(ctx context.Context, target sandbox.Sandbox) error {
	return a.run(ctx, target, []string{"mkdir", "-p", binDir, configDir, cacheDir, dataDir, toolsBinDir})
}

func (a Adapter) execOptions(options sandbox.ExecOptions) sandbox.ExecOptions {
	options.Env = append(append([]string(nil), a.Environment()...), options.Env...)
	return options
}

func (a Adapter) run(ctx context.Context, target sandbox.Sandbox, command []string) error {
	var stdout, stderr bytes.Buffer
	err := target.Exec(ctx, command, a.execOptions(sandbox.ExecOptions{Stdout: &stdout, Stderr: &stderr}))
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			return fmt.Errorf("run %s in sandbox: %w", strings.Join(command, " "), err)
		}
		return fmt.Errorf("run %s in sandbox: %w: %s", strings.Join(command, " "), err, detail)
	}
	return nil
}

func sandboxImage(ctx context.Context, target sandbox.Sandbox) (string, error) {
	info, err := target.Inspect(ctx)
	if err != nil {
		return "", fmt.Errorf("inspect sandbox for image: %w", err)
	}
	name := info.Labels["image"]
	if name == "" {
		return "", errors.New("sandbox does not declare a base image label")
	}
	if err := imagepkg.Validate(name); err != nil {
		return "", err
	}
	return name, nil
}

var (
	_ agent.Agent       = Adapter{}
	_ agent.EnvProvider = Adapter{}
)
