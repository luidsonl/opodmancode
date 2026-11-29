// Package opencode implements the OpenCode agent adapter. All installation,
// configuration, and launch work happens inside a sandbox through the Sandbox
// handle; this adapter never installs software on the host.
package opencode

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"

	"opodmancode/internal/agent"
	imagepkg "opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

const (
	stateRoot      = "/state"
	stateHome      = stateRoot + "/home"
	stateAgentDir  = stateRoot + "/agent/opencode"
	toolsBinDir    = stateRoot + "/tools/bin"
	binDir         = stateHome + "/.opencode/bin"
	binaryPath     = binDir + "/opencode"
	configDir      = stateHome + "/.config/opencode"
	cacheDir       = stateHome + "/.cache"
	dataDir        = stateHome + "/.local/share"
	packageMarker  = stateAgentDir + "/packages.manifest"
	installerPath  = "/tmp/opencode-install.sh"
	installerURL   = "https://opencode.ai/v2/install"
	legacyBinPath  = "/root/.opencode/bin/opencode"
	legacyConfPath = "/root/.config/opencode"
)

// Adapter declares OpenCode compatibility and owns distro-specific setup.
type Adapter struct{}

// New returns an OpenCode adapter instance.
func New() Adapter { return Adapter{} }

func (Adapter) Name() string { return "opencode" }

func (Adapter) Capabilities() agent.Capabilities {
	return agent.Capabilities{
		Providers: []string{"podman"},
		Images:    imagepkg.Supported(),
	}
}

// CheckAvailability is a no-op: no OpenCode software is required on the host.
func (Adapter) CheckAvailability(context.Context) error { return nil }

// Environment returns the volume-backed paths used by every process started
// for this agent. Caller-provided variables are appended after these values.
func (Adapter) Environment() []string {
	return []string{
		"HOME=" + stateHome,
		"XDG_CONFIG_HOME=" + stateHome + "/.config",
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
// The binary lands on the state volume through HOME; only the installer's
// temporary download uses the writable layer.
func (a Adapter) Install(ctx context.Context, target sandbox.Sandbox) error {
	if err := a.prepareState(ctx, target); err != nil {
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
	if err := a.prepareState(ctx, target); err != nil {
		return err
	}
	if _, err := a.Version(ctx, target); err != nil {
		return fmt.Errorf("verify OpenCode install: %w", err)
	}
	return nil
}

// EnsurePackages applies a declarative package manifest inside the sandbox.
// Packages are installed with distro-specific commands and tracked by a marker
// on the state volume; a new container always re-applies the manifest.
func (a Adapter) EnsurePackages(ctx context.Context, target sandbox.Sandbox, packages []string) error {
	if len(packages) == 0 {
		return nil
	}
	if err := a.prepareState(ctx, target); err != nil {
		return err
	}
	imageName, err := sandboxImage(ctx, target)
	if err != nil {
		return err
	}

	want := packageManifestHash(imageName, target.ID(), packages)
	current, err := a.output(ctx, target, []string{"cat", packageMarker})
	if err == nil && strings.TrimSpace(current) == want {
		return nil
	}

	var install [][]string
	switch imageName {
	case imagepkg.Debian:
		install = [][]string{
			{"apt-get", "update"},
			append([]string{"apt-get", "install", "-y", "--no-install-recommends"}, packages...),
		}
	case imagepkg.Alpine:
		install = [][]string{append([]string{"apk", "add", "--no-cache"}, packages...)}
	default:
		return fmt.Errorf("no package install steps for image %q", imageName)
	}
	for _, command := range install {
		if err := a.run(ctx, target, command); err != nil {
			return err
		}
	}

	if err := target.Exec(ctx, []string{"tee", packageMarker}, sandbox.ExecOptions{
		Stdin:  strings.NewReader(want + "\n"),
		Stderr: &bytes.Buffer{},
	}); err != nil {
		return fmt.Errorf("record package manifest: %w", err)
	}
	return nil
}

// Configure prepares the volume-backed config directory. v1 has no agent
// settings schema, so arbitrary settings fail explicitly instead of being
// silently ignored.
func (a Adapter) Configure(ctx context.Context, target sandbox.Sandbox, config agent.Config) error {
	if len(config.Settings) != 0 {
		return errors.New("OpenCode settings are not supported in v1")
	}
	return a.prepareState(ctx, target)
}

// Launch runs the installed OpenCode binary with forwarded stdio and TTY.
func (a Adapter) Launch(ctx context.Context, target sandbox.Sandbox, options agent.LaunchOptions) error {
	workingDir := options.WorkingDir
	if workingDir == "" {
		workingDir = "/workspace"
	}
	command := append([]string{binaryPath}, options.Args...)
	return target.Exec(ctx, command, a.execOptions(target, sandbox.ExecOptions{
		WorkingDir: workingDir,
		TTY:        options.TTY,
		Stdin:      options.Stdin,
		Stdout:     options.Stdout,
		Stderr:     options.Stderr,
	}))
}

// AuthInstructions returns guidance for the deliberate in-sandbox login flow.
// It never includes host credential paths or secret values.
func (Adapter) AuthInstructions() []string {
	return []string{
		"OpenCode credentials stay on this environment's state volume at " + stateHome + ".",
		"Run: " + binaryPath + " auth login",
		"Opodman Code does not copy, mount, prompt for, or store host credentials.",
	}
}

// Version verifies the in-sandbox binary and returns its reported version.
func (a Adapter) Version(ctx context.Context, target sandbox.Sandbox) (string, error) {
	var stdout, stderr bytes.Buffer
	err := target.Exec(ctx, []string{binaryPath, "--version"}, a.execOptions(target, sandbox.ExecOptions{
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

func (a Adapter) prepareState(ctx context.Context, target sandbox.Sandbox) error {
	if err := a.run(ctx, target, []string{
		"mkdir", "-p", binDir, configDir, cacheDir, dataDir, toolsBinDir, stateAgentDir,
		"/root/.opencode/bin", "/root/.config",
	}); err != nil {
		return err
	}
	// Legacy paths remain usable without moving credentials into the writable
	// layer. The environment's state variables are authoritative; symlink
	// failures are tolerated for pre-existing legacy directories.
	_ = a.run(ctx, target, []string{"ln", "-sfn", binaryPath, legacyBinPath})
	_ = a.run(ctx, target, []string{"ln", "-sfn", configDir, legacyConfPath})
	return nil
}

func (a Adapter) execOptions(target sandbox.Sandbox, options sandbox.ExecOptions) sandbox.ExecOptions {
	_ = target
	options.Env = append(append([]string(nil), a.Environment()...), options.Env...)
	return options
}

func (a Adapter) run(ctx context.Context, target sandbox.Sandbox, command []string) error {
	var stdout, stderr bytes.Buffer
	err := target.Exec(ctx, command, a.execOptions(target, sandbox.ExecOptions{Stdout: &stdout, Stderr: &stderr}))
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			return fmt.Errorf("run %s in sandbox: %w", strings.Join(command, " "), err)
		}
		return fmt.Errorf("run %s in sandbox: %w: %s", strings.Join(command, " "), err, detail)
	}
	return nil
}

func (a Adapter) output(ctx context.Context, target sandbox.Sandbox, command []string) (string, error) {
	var stdout, stderr bytes.Buffer
	err := target.Exec(ctx, command, a.execOptions(target, sandbox.ExecOptions{Stdout: &stdout, Stderr: &stderr}))
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			return "", fmt.Errorf("run %s in sandbox: %w", strings.Join(command, " "), err)
		}
		return "", fmt.Errorf("run %s in sandbox: %w: %s", strings.Join(command, " "), err, detail)
	}
	return stdout.String(), nil
}

func packageManifestHash(imageName, containerID string, packages []string) string {
	values := append([]string(nil), packages...)
	sort.Strings(values)
	sum := sha256.Sum256([]byte(imageName + "\n" + containerID + "\n" + strings.Join(values, "\n") + "\n"))
	return hex.EncodeToString(sum[:])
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
	_ agent.Agent            = Adapter{}
	_ agent.AuthGuide        = Adapter{}
	_ agent.StateEnv         = Adapter{}
	_ agent.PackageInstaller = Adapter{}
)
