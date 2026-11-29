package volumes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opodmancode/internal/sandbox"
)

func tempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func TestCanonicalizeRejectsRelativeTraversalSymlinkAndMissingPaths(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "project")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	got, err := Canonicalize(real)
	if err != nil || got != real {
		t.Fatalf("canonicalize = %q, %v; want %q", got, err, real)
	}

	cases := []struct {
		name string
		path string
		want error
	}{
		{name: "relative", path: "project"},
		{name: "traversal", path: root + "/project/../project"},
		{name: "symlink", path: link, want: ErrSymlink},
		{name: "missing", path: filepath.Join(root, "missing")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Canonicalize(tc.path)
			if err == nil {
				t.Fatalf("expected error for %q", tc.path)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.name == "traversal" && !errors.Is(err, ErrTraversal) {
				t.Fatalf("error = %v, want ErrTraversal", err)
			}
		})
	}
}

func TestAuthorizeCreatesSafePerEnvironmentMount(t *testing.T) {
	home := tempHome(t)
	project := filepath.Join(home, "projects", "api")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatalf("mkdir project: %v", err)
	}

	mount, err := Authorize(nil, project, "")
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if mount.Host != project || mount.Target != "/workspace/api" || mount.Mode != ModeReadWrite {
		t.Fatalf("mount = %+v", mount)
	}

	readOnly, err := Authorize(nil, project, ModeReadOnly)
	if err != nil || readOnly.Mode != ModeReadOnly {
		t.Fatalf("read-only mount = %+v, %v", readOnly, err)
	}
}

func TestAuthorizeRejectsSensitiveAndOverlappingPaths(t *testing.T) {
	home := tempHome(t)
	project := filepath.Join(home, "projects", "api")
	child := filepath.Join(project, "child")
	other := filepath.Join(home, "backup", "api")
	ssh := filepath.Join(home, ".ssh")
	for _, dir := range []string{project, child, other, ssh} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	if _, err := Authorize(nil, home, ModeReadWrite); !errors.Is(err, ErrSensitive) {
		t.Fatalf("home error = %v, want ErrSensitive", err)
	}
	if _, err := Authorize(nil, ssh, ModeReadWrite); !errors.Is(err, ErrSensitive) {
		t.Fatalf("ssh error = %v, want ErrSensitive", err)
	}

	first, err := Authorize(nil, project, ModeReadWrite)
	if err != nil {
		t.Fatalf("authorize first: %v", err)
	}
	if _, err := Authorize([]sandbox.Mount{first}, child, ModeReadWrite); !errors.Is(err, ErrOverlap) {
		t.Fatalf("overlap error = %v, want ErrOverlap", err)
	}
	if _, err := Authorize([]sandbox.Mount{first}, other, ModeReadWrite); !errors.Is(err, ErrConflict) {
		t.Fatalf("target conflict error = %v, want ErrConflict", err)
	}
}

func TestValidateStoredRejectsUnsafeMounts(t *testing.T) {
	tempHome(t)
	cases := []struct {
		name  string
		mount sandbox.Mount
	}{
		{name: "relative host", mount: sandbox.Mount{Host: "project", Target: "/workspace/api", Mode: "rw"}},
		{name: "traversal host", mount: sandbox.Mount{Host: "/tmp/../etc", Target: "/workspace/api", Mode: "rw"}},
		{name: "state target", mount: sandbox.Mount{Host: "/tmp/project", Target: "/state/project", Mode: "rw"}},
		{name: "workspace root", mount: sandbox.Mount{Host: "/tmp/project", Target: "/workspace", Mode: "rw"}},
		{name: "bad mode", mount: sandbox.Mount{Host: "/tmp/project", Target: "/workspace/api", Mode: "execute"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateStored([]sandbox.Mount{tc.mount}); err == nil {
				t.Fatalf("expected error for %+v", tc.mount)
			}
		})
	}
}

func TestResolveFindsOnlyAuthorizedMount(t *testing.T) {
	home := tempHome(t)
	project := filepath.Join(home, "projects", "api")
	unauthorized := filepath.Join(home, "projects", "web")
	for _, dir := range []string{project, unauthorized} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	mount, err := Authorize(nil, project, ModeReadOnly)
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}

	resolved, err := Resolve([]sandbox.Mount{mount}, project)
	if err != nil || resolved != mount {
		t.Fatalf("resolve = %+v, %v", resolved, err)
	}
	_, err = Resolve([]sandbox.Mount{mount}, unauthorized)
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unauthorized error = %v, want ErrUnauthorized", err)
	}
	if !strings.Contains(err.Error(), "volumes add") && !strings.Contains(err.Error(), "not authorized") {
		t.Fatalf("error should explain authorization failure: %v", err)
	}
}
