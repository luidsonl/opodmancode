// Package setup implements the first-run wizard without installing host
// software or creating sandboxes. Runtime and compatibility checks are real;
// sandbox installation is wired in later integration phases.
package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"opodmancode/internal/agent"
	"opodmancode/internal/app"
	"opodmancode/internal/config"
	"opodmancode/internal/image"
	"opodmancode/internal/registry"
	"opodmancode/internal/runtime"
	"opodmancode/internal/sandbox"
)

// Choices is the validated setup selection.
type Choices struct {
	Agent    string
	Provider string
	Image    string
}

// Result describes a completed setup run.
type Result struct {
	Choices Choices
	Runtime runtime.Report
}

// ConfigPathFunc resolves the global config path at execution time.
type ConfigPathFunc func() (string, error)

// DetectFunc reports installed runtimes.
type DetectFunc func(context.Context) runtime.Report

// Runner performs setup against injected registries and IO.
type Runner struct {
	Agents         *registry.Registry[agent.Agent]
	Providers      *registry.Registry[sandbox.SandboxProvider]
	ConfigPath     string
	ConfigPathFunc ConfigPathFunc
	Detect         DetectFunc
}

// New creates a setup runner with real runtime detection.
func New(agents *registry.Registry[agent.Agent], providers *registry.Registry[sandbox.SandboxProvider]) *Runner {
	return &Runner{
		Agents:         agents,
		Providers:      providers,
		ConfigPathFunc: config.DefaultPath,
		Detect:         runtime.Detect,
	}
}

// Run prompts for supported choices, validates them, checks Podman, and saves
// the global config. Empty input accepts the displayed default.
func (r *Runner) Run(ctx context.Context, in io.Reader, out io.Writer) (*config.Config, error) {
	choices, err := r.choose(in, out)
	if err != nil {
		return nil, err
	}

	a, err := r.Agents.Resolve(choices.Agent)
	if err != nil {
		return nil, fmt.Errorf("resolve agent: %w", err)
	}
	provider, err := r.Providers.Resolve(choices.Provider)
	if err != nil {
		return nil, fmt.Errorf("resolve provider: %w", err)
	}
	if err := image.Validate(choices.Image); err != nil {
		return nil, err
	}
	if err := app.CheckCompatibility(a, provider, choices.Image); err != nil {
		return nil, err
	}

	report := r.detect(ctx)
	if err := report.Error(); err != nil {
		return nil, fmt.Errorf("runtime check: %w", err)
	}

	path, err := r.configPath()
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	cfg, err := config.Load(path)
	if errors.Is(err, config.ErrNotInitialized) {
		cfg = config.New()
	} else if err != nil {
		return nil, err
	}
	if err := config.Save(path, cfg); err != nil {
		return nil, err
	}

	fmt.Fprintln(out, "Setup complete.")
	fmt.Fprintf(out, "Agent: %s\n", choices.Agent)
	fmt.Fprintf(out, "Provider: %s\n", choices.Provider)
	fmt.Fprintf(out, "Image: %s\n", choices.Image)
	fmt.Fprintf(out, "Podman: %s\n", report.Podman.Version)
	if report.Docker.Installed {
		fmt.Fprintln(out, "Docker: detected but unsupported; Podman will be used.")
	} else {
		fmt.Fprintln(out, "Docker: not detected.")
	}
	fmt.Fprintln(out, "Next: create an environment before launching an agent.")

	return cfg, nil
}

// EnsureConfig runs setup only when the global config does not exist.
func EnsureConfig(ctx context.Context, runner *Runner, in io.Reader, out io.Writer) error {
	path, err := runner.configPath()
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	_, err = config.Load(path)
	if err == nil {
		return nil
	}
	if !errors.Is(err, config.ErrNotInitialized) {
		return err
	}
	_, err = runner.Run(ctx, in, out)
	return err
}

func (r *Runner) choose(in io.Reader, out io.Writer) (Choices, error) {
	agents := r.Agents.Names()
	providers := r.Providers.Names()
	if len(agents) == 0 || len(providers) == 0 {
		return Choices{}, errors.New("no supported agent or provider is registered")
	}

	reader := bufio.NewReader(in)
	agentName, err := prompt(reader, out, "Agent", agents, agents[0])
	if err != nil {
		return Choices{}, err
	}
	providerName, err := prompt(reader, out, "Provider", providers, providers[0])
	if err != nil {
		return Choices{}, err
	}
	images := image.Supported()
	imageName, err := prompt(reader, out, "Image", images, image.Default())
	if err != nil {
		return Choices{}, err
	}

	return Choices{Agent: agentName, Provider: providerName, Image: imageName}, nil
}

func prompt(reader *bufio.Reader, out io.Writer, label string, options []string, fallback string) (string, error) {
	fmt.Fprintf(out, "%s (%s) [%s]: ", label, strings.Join(options, ", "), fallback)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read %s choice: %w", strings.ToLower(label), err)
	}
	value := strings.TrimSpace(line)
	if value == "" {
		return fallback, nil
	}
	for _, option := range options {
		if value == option {
			return value, nil
		}
	}
	return "", fmt.Errorf("unsupported %s %q; supported: %v", strings.ToLower(label), value, options)
}

func (r *Runner) detect(ctx context.Context) runtime.Report {
	if r.Detect == nil {
		return runtime.Detect(ctx)
	}
	return r.Detect(ctx)
}

func (r *Runner) configPath() (string, error) {
	if r.ConfigPath != "" {
		return r.ConfigPath, nil
	}
	if r.ConfigPathFunc != nil {
		return r.ConfigPathFunc()
	}
	return "", errors.New("config path is not configured")
}
