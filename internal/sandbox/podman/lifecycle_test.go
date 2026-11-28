package podman

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"opodmancode/internal/sandbox"
)

type runnerCall struct {
	args []string
	opts CommandOptions
}

type fakeRunner struct {
	calls          []runnerCall
	inspectOutputs map[string]string
	inspectErr     error
	runErr         error
}

func (f *fakeRunner) Run(_ context.Context, options CommandOptions, args ...string) error {
	f.calls = append(f.calls, runnerCall{args: append([]string(nil), args...), opts: options})
	return f.runErr
}

func (f *fakeRunner) Output(_ context.Context, args ...string) ([]byte, error) {
	f.calls = append(f.calls, runnerCall{args: append([]string(nil), args...)})
	if args[0] == "container" && args[1] == "inspect" {
		if f.inspectErr != nil {
			return nil, f.inspectErr
		}
		id := args[len(args)-1]
		out, ok := f.inspectOutputs[id]
		if !ok {
			return nil, errors.New("no such object")
		}
		return []byte(out), nil
	}
	if args[0] == "create" {
		return []byte("container-id\n"), nil
	}
	return nil, nil
}

func (f *fakeRunner) lastCall() runnerCall {
	if len(f.calls) == 0 {
		return runnerCall{}
	}
	return f.calls[len(f.calls)-1]
}

func inspectOutput(id, name, status string, labels map[string]string) string {
	encoded, err := json.Marshal(labels)
	if err != nil {
		panic(err)
	}
	return strings.Join([]string{id, "/" + name, status, string(encoded)}, "\t") + "\n"
}

func testLabels() map[string]string {
	return map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   "env-1",
		"environment-name": "development",
		"version":          "1",
	}
}

func testAdapter(runner CommandRunner) Adapter {
	return Adapter{runner: runner}
}

func TestCreateBuildsLabelledPersistentContainer(t *testing.T) {
	runner := &fakeRunner{
		inspectOutputs: map[string]string{
			"container-id": inspectOutput("container-id", "opodmancode-development", "created", testLabels()),
		},
	}
	a := testAdapter(runner)

	target, err := a.Create(context.Background(), sandbox.Config{
		Name:   "opodmancode-development",
		Image:  "debian:12-slim",
		Labels: testLabels(),
		Mounts: []sandbox.Mount{{Host: "/projects/api", Target: "/workspace/api", Mode: "rw"}},
		NetworkRules: []sandbox.NetworkRule{
			{Name: "mcp", Host: "host.containers.internal", Port: 3000, Protocol: "tcp"},
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if target.ID() != "container-id" {
		t.Fatalf("id = %q", target.ID())
	}

	createCall := runner.calls[0]
	joined := strings.Join(createCall.args, " ")
	for _, want := range []string{
		"create --name opodmancode-development",
		"--label app=opodmancode",
		"--label managed-by=opodmancode",
		"--label environment-id=env-1",
		"--label environment-name=development",
		"--label version=1",
		"--volume /projects/api:/workspace/api:rw",
		"debian:12-slim tail -f /dev/null",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("create args %q do not contain %q", joined, want)
		}
	}
	for _, forbidden := range []string{"--rm", "--publish", "-p "} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("create args contain forbidden %q: %s", forbidden, joined)
		}
	}
}

func TestCreateRejectsMissingOwnershipLabels(t *testing.T) {
	runner := &fakeRunner{}
	if _, err := testAdapter(runner).Create(context.Background(), sandbox.Config{
		Name:  "unowned",
		Image: "debian:12-slim",
	}); err == nil {
		t.Fatal("expected ownership label error")
	}
	if len(runner.calls) != 0 {
		t.Fatal("podman was called for unowned config")
	}
}

func TestAttachOnlyReturnsOwnedContainers(t *testing.T) {
	unowned := testLabels()
	delete(unowned, "app")
	runner := &fakeRunner{
		inspectOutputs: map[string]string{
			"unowned": inspectOutput("unowned", "some-container", "running", unowned),
			"missing": "",
		},
	}
	delete(runner.inspectOutputs, "missing")
	a := testAdapter(runner)

	if _, err := a.Attach(context.Background(), "unowned"); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("unowned attach error = %v, want ErrNotFound", err)
	}
	if _, err := a.Attach(context.Background(), "missing"); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("missing attach error = %v, want ErrNotFound", err)
	}
}

func TestManagedLifecycleCommandsVerifyOwnershipFirst(t *testing.T) {
	labels := testLabels()
	runner := &fakeRunner{
		inspectOutputs: map[string]string{
			"container-id": inspectOutput("container-id", "opodmancode-development", "running", labels),
		},
	}
	a := testAdapter(runner)
	target, err := a.Attach(context.Background(), "container-id")
	if err != nil {
		t.Fatalf("attach: %v", err)
	}

	for _, tc := range []struct {
		name string
		run  func() error
		want string
	}{
		{name: "start", run: func() error { return target.Start(context.Background()) }, want: "container start container-id"},
		{name: "stop", run: func() error { return target.Stop(context.Background()) }, want: "container stop container-id"},
		{name: "restart", run: func() error { return target.Restart(context.Background()) }, want: "container restart container-id"},
	} {
		runner.calls = nil
		if err := tc.run(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(runner.calls) < 2 {
			t.Fatalf("%s: expected inspect before command, calls = %v", tc.name, runner.calls)
		}
		if strings.Join(runner.calls[0].args, " ") != "container inspect --format "+inspectFormat+" container-id" {
			t.Fatalf("%s: first call = %v", tc.name, runner.calls[0].args)
		}
		if got := strings.Join(runner.lastCall().args, " "); got != tc.want {
			t.Fatalf("%s: command = %q, want %q", tc.name, got, tc.want)
		}
	}

	runner.calls = nil
	if err := a.Remove(context.Background(), "container-id"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if got := strings.Join(runner.lastCall().args, " "); got != "container rm --force container-id" {
		t.Fatalf("remove command = %q", got)
	}
}

func TestManagedCommandStopsWhenLabelsNoLongerMatch(t *testing.T) {
	labels := testLabels()
	runner := &fakeRunner{
		inspectOutputs: map[string]string{
			"container-id": inspectOutput("container-id", "opodmancode-development", "running", labels),
		},
	}
	a := testAdapter(runner)
	target, err := a.Attach(context.Background(), "container-id")
	if err != nil {
		t.Fatalf("attach: %v", err)
	}

	labels["environment-id"] = "other-env"
	runner.inspectOutputs["container-id"] = inspectOutput("container-id", "opodmancode-development", "running", labels)

	if err := target.Start(context.Background()); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("start error = %v, want ErrNotFound", err)
	}
	for _, call := range runner.calls {
		if call.args[0] == "container" && (call.args[1] == "start" || call.args[1] == "stop" || call.args[1] == "rm") {
			t.Fatalf("mutating call on unowned container: %v", call.args)
		}
	}
}

func TestExecAndShellForwardArgvAndStdio(t *testing.T) {
	runner := &fakeRunner{
		inspectOutputs: map[string]string{
			"container-id": inspectOutput("container-id", "opodmancode-development", "running", testLabels()),
		},
	}
	a := testAdapter(runner)
	target, err := a.Attach(context.Background(), "container-id")
	if err != nil {
		t.Fatalf("attach: %v", err)
	}

	stdin := strings.NewReader("input")
	var stdout, stderr bytes.Buffer
	if err := target.Exec(context.Background(), []string{"opencode", "run", "--flag"}, sandbox.ExecOptions{
		WorkingDir: "/workspace",
		Env:        []string{"KEY=value"},
		TTY:        true,
		Stdin:      stdin,
		Stdout:     &stdout,
		Stderr:     &stderr,
	}); err != nil {
		t.Fatalf("exec: %v", err)
	}
	call := runner.lastCall()
	want := "exec --interactive --tty --workdir /workspace --env KEY=value container-id opencode run --flag"
	if got := strings.Join(call.args, " "); got != want {
		t.Fatalf("exec args = %q, want %q", got, want)
	}
	if call.opts.Stdin != stdin || call.opts.Stdout != &stdout || call.opts.Stderr != &stderr || !call.opts.TTY {
		t.Fatalf("exec stdio/TTY not forwarded: %+v", call.opts)
	}

	runner.calls = nil
	if err := target.Shell(context.Background(), sandbox.ShellOptions{TTY: true, Stdout: &stdout}); err != nil {
		t.Fatalf("shell: %v", err)
	}
	call = runner.lastCall()
	want = "exec --interactive --tty container-id /bin/sh"
	if got := strings.Join(call.args, " "); got != want {
		t.Fatalf("shell args = %q, want %q", got, want)
	}
	if call.opts.Stdout != &stdout || !call.opts.TTY {
		t.Fatalf("shell stdio/TTY not forwarded: %+v", call.opts)
	}
}

func TestMapStatus(t *testing.T) {
	tests := map[string]sandbox.Status{
		"running": sandbox.StatusRunning,
		"created": sandbox.StatusStopped,
		"exited":  sandbox.StatusStopped,
		"paused":  sandbox.StatusStopped,
		"broken":  sandbox.StatusUnknown,
	}
	for raw, want := range tests {
		if got := mapStatus(raw); got != want {
			t.Fatalf("mapStatus(%q) = %q, want %q", raw, got, want)
		}
	}
}
