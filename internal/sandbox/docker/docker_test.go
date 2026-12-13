package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"opodmancode/internal/image"
	"opodmancode/internal/sandbox"
)

type fakeRunner struct {
	calls      [][]string
	runOptions []CommandOptions
	labels     map[string]string
	inspectErr error
	runErr     error
	outputErr  error
	inspectOut []byte
}

func (f *fakeRunner) Run(_ context.Context, options CommandOptions, args ...string) error {
	f.calls = append(f.calls, append([]string(nil), args...))
	f.runOptions = append(f.runOptions, options)
	return f.runErr
}

func (f *fakeRunner) Output(_ context.Context, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string(nil), args...))
	if f.outputErr != nil {
		return nil, f.outputErr
	}
	if len(args) >= 2 && args[0] == "container" && args[1] == "inspect" {
		if f.inspectErr != nil {
			return nil, f.inspectErr
		}
		if len(f.inspectOut) > 0 {
			return f.inspectOut, nil
		}
		payload := map[string]any{
			"Id":     "container-id",
			"Name":   "/managed-container",
			"State":  map[string]any{"Status": "running"},
			"Config": map[string]any{"Labels": f.labels},
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		return encoded, nil
	}
	return []byte("container-id\n"), nil
}

func ownedLabels() map[string]string {
	return map[string]string{
		"app":              "opodmancode",
		"managed-by":       "opodmancode",
		"environment-id":   "env-id",
		"environment-name": "curious_otter",
		"version":          "3",
		"workspace":        "/work/project",
		"mounts":           `[{"host":"/work/project","target":"/workspace","mode":"rw"}]`,
		"agent":            "opencode",
		"provider":         "docker",
		"network":          "default",
	}
}

func createConfig(network string) sandbox.Config {
	return sandbox.Config{
		Name:    "opodmancode-curious_otter",
		Image:   image.Debian,
		Labels:  ownedLabels(),
		Mounts:  []sandbox.Mount{{Host: "/work/project", Target: "/workspace", Mode: "rw"}},
		Network: network,
	}
}

func joinedCall(calls [][]string, want string) []string {
	for _, call := range calls {
		if strings.Join(call, " ") == want {
			return call
		}
	}
	return nil
}

func TestCreateUsesArgvWithMountLabelsAndHostNetwork(t *testing.T) {
	runner := &fakeRunner{labels: ownedLabels()}
	adapter := Adapter{runner: runner}
	config := createConfig("host")

	if _, err := adapter.Create(context.Background(), config); err != nil {
		t.Fatalf("create: %v", err)
	}
	createCall := joinedCall(runner.calls, fmt.Sprintf("create --name %s --app=opodmancode", config.Name))
	if createCall == nil {
		// Label order is deterministic but the full string is long; find the
		// create call by its first two arguments instead.
		for _, call := range runner.calls {
			if len(call) > 2 && call[0] == "create" && call[1] == "--name" {
				createCall = call
				break
			}
		}
	}
	if createCall == nil {
		t.Fatalf("no create call in %v", runner.calls)
	}
	joined := strings.Join(createCall, " ")
	for _, want := range []string{
		"--label app=opodmancode",
		"--label environment-id=env-id",
		"--label environment-name=curious_otter",
		"--volume /work/project:/workspace:rw,Z",
		"--network host",
		image.Debian + " tail -f /dev/null",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("create args %q do not contain %q", joined, want)
		}
	}
	if strings.Contains(joined, "--rm") || strings.Contains(joined, "volume create") || strings.Contains(joined, "/state") {
		t.Fatalf("create args contain forbidden option: %q", joined)
	}
}

func TestCreateDefaultNetworkDoesNotPassNetworkFlag(t *testing.T) {
	runner := &fakeRunner{labels: ownedLabels()}
	adapter := Adapter{runner: runner}
	if _, err := adapter.Create(context.Background(), createConfig("default")); err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, call := range runner.calls {
		if len(call) > 2 && call[0] == "create" {
			if strings.Contains(strings.Join(call, " "), "--network") {
				t.Fatalf("default network must not pass --network: %v", call)
			}
			return
		}
	}
	t.Fatalf("no create call in %v", runner.calls)
}

func TestCreateRejectsUnsupportedNetworkAndUnownedLabels(t *testing.T) {
	runner := &fakeRunner{labels: ownedLabels()}
	adapter := Adapter{runner: runner}
	config := createConfig("bridge")
	if _, err := adapter.Create(context.Background(), config); err == nil || !strings.Contains(err.Error(), "unsupported network mode") {
		t.Fatalf("network error = %v", err)
	}

	config = createConfig("default")
	delete(config.Labels, "app")
	if _, err := adapter.Create(context.Background(), config); err == nil || !strings.Contains(err.Error(), "ownership label") {
		t.Fatalf("ownership error = %v", err)
	}
}

func TestAttachRejectsUnownedAndMismatchedContainers(t *testing.T) {
	adapter := Adapter{runner: &fakeRunner{labels: map[string]string{"environment-id": "other"}}}
	if _, err := adapter.Attach(context.Background(), "unrelated", ownedLabels()); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("unowned attach error = %v, want ErrNotFound", err)
	}

	labels := ownedLabels()
	labels["environment-id"] = "different-id"
	adapter = Adapter{runner: &fakeRunner{labels: labels}}
	if _, err := adapter.Attach(context.Background(), "managed", ownedLabels()); !errors.Is(err, sandbox.ErrOwnershipMismatch) {
		t.Fatalf("mismatched attach error = %v, want ErrOwnershipMismatch", err)
	}
}

func TestRemoveRejectsMismatchedOwnershipLabels(t *testing.T) {
	labels := ownedLabels()
	labels["environment-name"] = "brave_panda"
	runner := &fakeRunner{labels: labels}
	adapter := Adapter{runner: runner}
	if err := adapter.Remove(context.Background(), "managed", ownedLabels()); !errors.Is(err, sandbox.ErrOwnershipMismatch) {
		t.Fatalf("remove error = %v, want ErrOwnershipMismatch", err)
	}
	for _, call := range runner.calls {
		if len(call) >= 2 && call[0] == "container" && call[1] == "rm" {
			t.Fatalf("mismatched container was removed: %v", call)
		}
	}
}

func TestAdapterDeclaresOnlySupportedCombinations(t *testing.T) {
	adapter := New()
	if adapter.Name() != "docker" {
		t.Fatalf("name = %q, want docker", adapter.Name())
	}
	capabilities := adapter.Capabilities()
	wantAgents := []string{"opencode", "claude-code"}
	if len(capabilities.Agents) != len(wantAgents) {
		t.Fatalf("agents = %v, want %v", capabilities.Agents, wantAgents)
	}
	for i, want := range wantAgents {
		if capabilities.Agents[i] != want {
			t.Fatalf("agents[%d] = %q, want %q", i, capabilities.Agents[i], want)
		}
	}
	for _, name := range image.Supported() {
		if !capabilities.SupportsImage(name) {
			t.Fatalf("missing image support: %s", name)
		}
	}
}

func TestInspectMapsDockerNotFound(t *testing.T) {
	runner := &fakeRunner{inspectErr: errors.New("Error response from daemon: No such container: missing")}
	adapter := Adapter{runner: runner}

	if _, err := adapter.Attach(context.Background(), "missing", ownedLabels()); !errors.Is(err, sandbox.ErrNotFound) {
		t.Fatalf("attach error = %v, want ErrNotFound", err)
	}
}

func TestStartStopRestartUseContainerCommands(t *testing.T) {
	runner := &fakeRunner{labels: ownedLabels()}
	adapter := Adapter{runner: runner}
	h := &container{adapter: adapter, id: "opodmancode-curious_otter", name: "opodmancode-curious_otter", labels: ownedLabels()}

	if err := h.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := h.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := h.Restart(context.Background()); err != nil {
		t.Fatalf("restart: %v", err)
	}
	for _, want := range [][]string{{"container", "start", h.id}, {"container", "stop", h.id}, {"container", "restart", h.id}} {
		if joinedCall(runner.calls, strings.Join(want, " ")) == nil {
			t.Fatalf("missing call %v in %v", want, runner.calls)
		}
	}
}

func TestExecPassesArgvWorkdirEnvAndTTY(t *testing.T) {
	runner := &fakeRunner{labels: ownedLabels()}
	adapter := Adapter{runner: runner}
	h := &container{adapter: adapter, id: "cid", name: "curious_otter", labels: ownedLabels()}
	stdin, stdout, stderr := strings.NewReader(""), &strings.Builder{}, &strings.Builder{}
	err := h.Exec(context.Background(), []string{"sh", "-lc", "echo hi"}, sandbox.ExecOptions{
		WorkingDir: "/workspace/api",
		Env:        []string{"A=1", "B=2"},
		TTY:        true,
		Stdin:      stdin,
		Stdout:     stdout,
		Stderr:     stderr,
	})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	want := []string{"exec", "--interactive", "--tty", "--workdir", "/workspace/api", "--env", "A=1", "--env", "B=2", "cid", "sh", "-lc", "echo hi"}
	if joinedCall(runner.calls, strings.Join(want, " ")) == nil {
		t.Fatalf("missing exec call %v in %v", want, runner.calls)
	}
	if len(runner.runOptions) == 0 || !runner.runOptions[0].TTY || runner.runOptions[0].Stdin != stdin || runner.runOptions[0].Stdout != stdout || runner.runOptions[0].Stderr != stderr {
		t.Fatalf("exec options = %+v", runner.runOptions)
	}
}

func TestShellUsesBashLoginWithWorkdirAndTTY(t *testing.T) {
	runner := &fakeRunner{labels: ownedLabels()}
	adapter := Adapter{runner: runner}
	h := &container{adapter: adapter, id: "cid", name: "curious_otter", labels: ownedLabels()}
	stdin, stdout, stderr := strings.NewReader(""), &strings.Builder{}, &strings.Builder{}
	err := h.Shell(context.Background(), sandbox.ShellOptions{
		WorkingDir: "/workspace",
		Env:        []string{"TERM=xterm-256color"},
		TTY:        true,
		Stdin:      stdin,
		Stdout:     stdout,
		Stderr:     stderr,
	})
	if err != nil {
		t.Fatalf("shell: %v", err)
	}
	want := []string{"exec", "--interactive", "--tty", "--workdir", "/workspace", "--env", "TERM=xterm-256color", "cid", "/bin/sh"}
	if joinedCall(runner.calls, strings.Join(want, " ")) == nil {
		t.Fatalf("missing shell call %v in %v", want, runner.calls)
	}
	if len(runner.runOptions) == 0 || !runner.runOptions[0].TTY {
		t.Fatalf("shell options = %+v", runner.runOptions)
	}
}

func TestRemoveDeletesOwnedContainer(t *testing.T) {
	runner := &fakeRunner{labels: ownedLabels()}
	adapter := Adapter{runner: runner}
	if err := adapter.Remove(context.Background(), "cid", ownedLabels()); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if joinedCall(runner.calls, "container rm --force cid") == nil {
		t.Fatalf("missing remove call in %v", runner.calls)
	}
}

func TestCreateVerifiesOwnershipAfterCreate(t *testing.T) {
	runner := &fakeRunner{labels: map[string]string{
		"app": "opodmancode", "managed-by": "opodmancode",
		"environment-id": "other", "environment-name": "curious_otter", "version": "3",
		"workspace": "/work/project", "mounts": `[{"host":"/work/project","target":"/workspace","mode":"rw"}]`,
		"agent": "opencode", "provider": "docker", "network": "default",
	}}
	adapter := Adapter{runner: runner}
	_, err := adapter.Create(context.Background(), createConfig("default"))
	if !errors.Is(err, sandbox.ErrOwnershipMismatch) {
		t.Fatalf("create ownership error = %v, want ErrOwnershipMismatch", err)
	}
}

func TestOwnershipVerificationRequiresCompleteLabelSet(t *testing.T) {
	labels := ownedLabels()
	delete(labels, "workspace")
	runner := &fakeRunner{labels: labels}
	adapter := Adapter{runner: runner}
	_, err := adapter.Attach(context.Background(), "cid", ownedLabels())
	if !errors.Is(err, sandbox.ErrOwnershipMismatch) {
		t.Fatalf("attach error = %v, want ErrOwnershipMismatch", err)
	}
}

func TestInspectAcceptsListFormat(t *testing.T) {
	labels := ownedLabels()
	payload, err := json.Marshal([]map[string]any{{
		"Id":     "container-id",
		"Name":   "/managed-container",
		"State":  map[string]any{"Status": "running"},
		"Config": map[string]any{"Labels": labels},
	}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	runner := &fakeRunner{inspectOut: payload}
	adapter := Adapter{runner: runner}
	sb, err := adapter.Attach(context.Background(), "container-id", ownedLabels())
	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	if sb.ID() != "container-id" {
		t.Fatalf("id=%q", sb.ID())
	}
}
