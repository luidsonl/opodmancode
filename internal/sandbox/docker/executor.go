package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

// CommandOptions controls stdio for one argv-only command.
type CommandOptions struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	TTY    bool
}

// NotifyFunc and StopFunc mirror os/signal so tests can inject them.
type (
	NotifyFunc func(chan<- os.Signal, ...os.Signal)
	StopFunc   func(chan<- os.Signal)
)

// Executor runs the Docker CLI using argv slices only. It never invokes a
// shell and never builds a command string.
type Executor struct {
	Path         string
	LookPath     func(string) (string, error)
	NotifySignal NotifyFunc
	StopSignal   StopFunc
}

// NewExecutor returns an executor that resolves docker from PATH.
func NewExecutor() Executor {
	return Executor{
		LookPath:     exec.LookPath,
		NotifySignal: signal.Notify,
		StopSignal:   signal.Stop,
	}
}

// Run executes one command with context cancellation and signal forwarding.
func (e Executor) Run(ctx context.Context, options CommandOptions, args ...string) error {
	if len(args) == 0 {
		return errors.New("docker command is empty")
	}

	path, err := e.binary()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = options.Stdin
	cmd.Stdout = options.Stdout
	cmd.Stderr = options.Stderr

	stop := e.forwardSignals(ctx, processSignalTarget{cmd: cmd})
	defer stop()

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run docker %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// Output runs a command and returns stdout with actionable stderr context.
func (e Executor) Output(ctx context.Context, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	err := e.Run(ctx, CommandOptions{Stdout: &stdout, Stderr: &stderr}, args...)
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail == "" {
			return stdout.Bytes(), err
		}
		return stdout.Bytes(), fmt.Errorf("%w: %s", err, detail)
	}
	return stdout.Bytes(), nil
}

func (e Executor) binary() (string, error) {
	if e.Path != "" {
		return e.Path, nil
	}
	lookPath := e.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	path, err := lookPath("docker")
	if err != nil {
		return "", fmt.Errorf("find docker on PATH: %w", err)
	}
	return path, nil
}

type signalTarget interface {
	Signal(os.Signal) error
}

type processSignalTarget struct {
	cmd *exec.Cmd
}

func (p processSignalTarget) Signal(sig os.Signal) error {
	if p.cmd.Process == nil {
		return errors.New("process is not started")
	}
	return p.cmd.Process.Signal(sig)
}

func (e Executor) forwardSignals(ctx context.Context, target signalTarget) func() {
	notify := e.NotifySignal
	stop := e.StopSignal
	if notify == nil || stop == nil {
		return func() {}
	}

	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	channel := make(chan os.Signal, len(signals))
	notify(channel, signals...)
	done := make(chan struct{})

	go func() {
		for {
			select {
			case sig := <-channel:
				_ = target.Signal(sig)
			case <-ctx.Done():
				return
			case <-done:
				return
			}
		}
	}()

	return func() {
		close(done)
		stop(channel)
	}
}
