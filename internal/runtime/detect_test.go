package runtime

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestDetectWithPrefersPodmanAndReportsDocker(t *testing.T) {
	var probed []string
	lookPath := func(name string) (string, error) {
		probed = append(probed, name)
		return "/usr/bin/" + name, nil
	}
	version := func(_ context.Context, path string) (string, error) {
		if strings.HasSuffix(path, "podman") {
			return "podman version 5.0.0\n", nil
		}
		return "Docker version 27.0.0\n", nil
	}

	report := DetectWith(context.Background(), lookPath, version)

	if len(probed) < 2 || probed[0] != string(Podman) {
		t.Fatalf("probe order = %v, want podman first", probed)
	}
	selected, ok := report.Selected()
	if !ok || selected.Name != Podman {
		t.Fatalf("selected = %+v, ok = %v, want podman", selected, ok)
	}
	if selected.Version != "podman version 5.0.0" {
		t.Fatalf("podman version = %q", selected.Version)
	}
	if !report.Docker.Installed {
		t.Fatal("expected docker to be reported as installed")
	}
	if err := report.Error(); err != nil {
		t.Fatalf("report error = %v, want nil", err)
	}
}

func TestDetectWithDockerOnlyDoesNotFallBack(t *testing.T) {
	lookPath := func(name string) (string, error) {
		if name == string(Docker) {
			return "/usr/bin/docker", nil
		}
		return "", exec.ErrNotFound
	}
	version := func(_ context.Context, _ string) (string, error) {
		return "Docker version 27.0.0", nil
	}

	report := DetectWith(context.Background(), lookPath, version)
	if _, ok := report.Selected(); ok {
		t.Fatal("docker must not be selected as a provider")
	}
	err := report.Error()
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("error = %v, want unsupported-docker message", err)
	}
}

func TestDetectWithNoRuntimeGivesActionableError(t *testing.T) {
	lookPath := func(string) (string, error) { return "", exec.ErrNotFound }
	version := func(context.Context, string) (string, error) { return "", nil }

	report := DetectWith(context.Background(), lookPath, version)
	err := report.Error()
	if err == nil || !strings.Contains(err.Error(), "podman is required") {
		t.Fatalf("error = %v, want podman requirement", err)
	}
}

func TestPreferredRuntimeIsPodman(t *testing.T) {
	var report Report
	if report.Preferred() != Podman {
		t.Fatalf("preferred = %q, want podman", report.Preferred())
	}
}
