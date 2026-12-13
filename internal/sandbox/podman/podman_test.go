package podman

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
	labels     map[string]string
	inspectErr error
	inspectOut []byte
}

func (f *fakeRunner) Run(_ context.Context, _ CommandOptions, args ...string) error {
	f.calls = append(f.calls, append([]string(nil), args...))
	return nil
}

func (f *fakeRunner) Output(_ context.Context, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string(nil), args...))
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
		"directory":        "/work/project",
		"image":            image.Debian,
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
	if adapter.Name() != "podman" {
		t.Fatalf("name = %q, want podman", adapter.Name())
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
