package podman

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExecutorRunUsesArgvWithoutShell(t *testing.T) {
	var out, errOut bytes.Buffer
	e := Executor{Path: "/bin/echo"}

	err := e.Run(context.Background(), CommandOptions{
		Stdout: &out,
		Stderr: &errOut,
	}, "hello", "world")

	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := out.String(); got != "hello world\n" {
		t.Fatalf("stdout = %q, want %q", got, "hello world\n")
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestExecutorOutputIncludesActionableContext(t *testing.T) {
	e := Executor{Path: "/bin/ls"}

	_, err := e.Output(context.Background(), "/definitely/not/here")

	if err == nil {
		t.Fatal("expected command error")
	}
	if !strings.Contains(err.Error(), "/definitely/not/here") {
		t.Fatalf("error = %q, want path context", err)
	}
}

func TestExecutorHonorsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	e := Executor{Path: "/bin/sleep"}
	err := e.Run(ctx, CommandOptions{}, "5")

	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if !errors.Is(err, context.Canceled) && !strings.Contains(err.Error(), "signal: killed") {
		t.Fatalf("error = %v, want cancellation", err)
	}
}

func TestExecutorResolvesPodmanFromInjectedPath(t *testing.T) {
	var requested string
	e := Executor{
		LookPath: func(name string) (string, error) {
			requested = name
			return "/bin/echo", nil
		},
	}

	out, err := e.Output(context.Background(), "resolved")

	if err != nil {
		t.Fatalf("output: %v", err)
	}
	if requested != "podman" {
		t.Fatalf("looked up %q, want podman", requested)
	}
	if strings.TrimSpace(string(out)) != "resolved" {
		t.Fatalf("output = %q", out)
	}
}

func TestExecutorRejectsEmptyCommand(t *testing.T) {
	if err := (Executor{Path: "/bin/echo"}).Run(context.Background(), CommandOptions{}); err == nil {
		t.Fatal("expected empty-command error")
	}
}

type recordingSignalTarget struct {
	signals chan os.Signal
}

func (r *recordingSignalTarget) Signal(sig os.Signal) error {
	r.signals <- sig
	return nil
}

func TestForwardSignalsForwardsAndStops(t *testing.T) {
	var channel chan<- os.Signal
	stopped := false
	e := Executor{
		NotifySignal: func(ch chan<- os.Signal, _ ...os.Signal) { channel = ch },
		StopSignal:   func(chan<- os.Signal) { stopped = true },
	}
	target := &recordingSignalTarget{signals: make(chan os.Signal, 1)}

	cleanup := e.forwardSignals(context.Background(), target)
	channel <- os.Interrupt

	select {
	case sig := <-target.signals:
		if sig != os.Interrupt {
			t.Fatalf("forwarded %v, want interrupt", sig)
		}
	case <-time.After(time.Second):
		t.Fatal("signal was not forwarded")
	}

	cleanup()
	if !stopped {
		t.Fatal("signal registration was not stopped")
	}
}
