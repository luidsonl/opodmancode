package volumes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveCanonicalizesSymlinksAndRelativePaths(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "project")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatalf("create project dir: %v", err)
	}
	link := filepath.Join(root, "shortcut")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	t.Chdir(root)
	got, err := Resolve("./shortcut")
	if err != nil {
		t.Fatalf("resolve relative symlink: %v", err)
	}
	if got != realDir {
		t.Fatalf("resolved = %q, want %q", got, realDir)
	}
}

func TestResolveRejectsRelativeTraversal(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Resolve("../repo"); !errors.Is(err, ErrTraversal) {
		t.Fatalf("relative traversal error = %v, want ErrTraversal", err)
	}
	if _, err := Resolve("./repo/../other"); !errors.Is(err, ErrTraversal) {
		t.Fatalf("mixed traversal error = %v, want ErrTraversal", err)
	}
}

func TestCanonicalizeRejectsTraversalAndFiles(t *testing.T) {
	if _, err := Canonicalize("/tmp/../etc"); !errors.Is(err, ErrTraversal) {
		t.Fatalf("traversal error = %v, want ErrTraversal", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := Canonicalize(file); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("file error = %v, want not-a-directory", err)
	}
}

func TestWorkDirMapsCoveredDescendantsOnly(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "services", "api")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatalf("create child dir: %v", err)
	}

	got, err := WorkDir(root, root)
	if err != nil || got != WorkspaceRoot {
		t.Fatalf("root workdir = %q, err = %v", got, err)
	}
	got, err = WorkDir(root, child)
	if err != nil || got != "/workspace/services/api" {
		t.Fatalf("child workdir = %q, err = %v", got, err)
	}
	if Covers(child, root) {
		t.Fatal("child root must not cover its parent")
	}
	if _, err := WorkDir(root, filepath.Dir(root)); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("outside error = %v, want ErrOutsideRoot", err)
	}
}

func TestMountValidation(t *testing.T) {
	root := t.TempDir()
	mount := NewMount(root)
	if err := ValidateMount(mount); err != nil {
		t.Fatalf("validate mount: %v", err)
	}
	if mount.Host != root || mount.Target != WorkspaceRoot || mount.Mode != ModeReadWrite {
		t.Fatalf("unexpected mount: %+v", mount)
	}

	mount.Target = "/workspace/other"
	if err := ValidateMount(mount); !errors.Is(err, ErrInvalidMount) {
		t.Fatalf("bad target error = %v, want ErrInvalidMount", err)
	}
}

func TestValidateStoredDirectoryRejectsTraversal(t *testing.T) {
	if err := ValidateStoredDirectory("/work/../etc"); !errors.Is(err, ErrTraversal) {
		t.Fatalf("traversal error = %v, want ErrTraversal", err)
	}
}
