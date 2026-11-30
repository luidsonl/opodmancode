package runtime

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestDetectWithProbesPodmanThenDocker(t *testing.T) {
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
	if len(probed) < 2 || probed[0] != string(Podman) || probed[1] != string(Docker) {
		t.Fatalf("probe order = %v, want podman then docker", probed)
	}
	if report.Podman.Version != "podman version 5.0.0" || report.Docker.Version != "Docker version 27.0.0" {
		t.Fatalf("report = %+v", report)
	}
}

func TestErrorForActiveRequiresActiveRuntimeNoFallback(t *testing.T) {
	lookPath := func(name string) (string, error) {
		if name == string(Docker) {
			return "/usr/bin/docker", nil
		}
		return "", exec.ErrNotFound
	}
	version := func(context.Context, string) (string, error) { return "Docker version 27.0.0", nil }
	report := DetectWith(context.Background(), lookPath, version)

	err := report.ErrorForActive(Podman)
	if err == nil || !strings.Contains(err.Error(), "podman is the active provider") || !strings.Contains(err.Error(), "not selectable") {
		t.Fatalf("podman active error = %v", err)
	}
	if err := report.ErrorForActive(Docker); err != nil {
		t.Fatalf("docker active error = %v, want nil", err)
	}
}

func TestErrorForActiveDockerMissingReportsPodmanDiagnosticOnly(t *testing.T) {
	lookPath := func(name string) (string, error) {
		if name == string(Podman) {
			return "/usr/bin/podman", nil
		}
		return "", exec.ErrNotFound
	}
	version := func(context.Context, string) (string, error) { return "podman version 5.0.0", nil }
	report := DetectWith(context.Background(), lookPath, version)

	err := report.ErrorForActive(Docker)
	if err == nil || !strings.Contains(err.Error(), "docker is the active provider") || !strings.Contains(err.Error(), "podman is installed") {
		t.Fatalf("docker active error = %v", err)
	}
	if diag := report.DiagnosticForInactive(Docker); !strings.Contains(diag, "podman is installed") {
		t.Fatalf("diagnostic = %q", diag)
	}
}

func TestErrorForActiveNoRuntimeGivesActionableError(t *testing.T) {
	lookPath := func(string) (string, error) { return "", exec.ErrNotFound }
	version := func(context.Context, string) (string, error) { return "", nil }
	report := DetectWith(context.Background(), lookPath, version)
	err := report.ErrorForActive(Podman)
	if err == nil || !strings.Contains(err.Error(), "podman is the active provider") {
		t.Fatalf("error = %v", err)
	}
}

func TestErrorForActiveRejectsUnsupportedName(t *testing.T) {
	report := DetectWith(context.Background(),
		func(string) (string, error) { return "/usr/bin/podman", nil },
		func(context.Context, string) (string, error) { return "podman version 5.0.0", nil },
	)
	err := report.ErrorForActive(Name("containerd"))
	if err == nil || !strings.Contains(err.Error(), "unsupported active provider") {
		t.Fatalf("unsupported active error = %v", err)
	}
}

func TestResolveAutoPrefersPodmanThenDocker(t *testing.T) {
	report := Report{Podman: Status{Name: Podman, Installed: true}, Docker: Status{Name: Docker, Installed: true}}
	got, err := report.ResolveAuto()
	if err != nil || got != Podman {
		t.Fatalf("ResolveAuto() = %q, %v, want podman", got, err)
	}

	report = Report{Docker: Status{Name: Docker, Installed: true}}
	got, err = report.ResolveAuto()
	if err != nil || got != Docker {
		t.Fatalf("ResolveAuto() = %q, %v, want docker", got, err)
	}
}

func TestResolveAutoFailsWhenNoRuntimeInstalled(t *testing.T) {
	_, err := (Report{}).ResolveAuto()
	if err == nil || !strings.Contains(err.Error(), "no supported container runtime found") {
		t.Fatalf("ResolveAuto() error = %v", err)
	}
}
