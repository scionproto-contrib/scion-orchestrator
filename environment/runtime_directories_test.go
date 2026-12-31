package environment

import (
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateRuntimeDirectories(t *testing.T) {
	root := t.TempDir()

	db := filepath.Join(root, "database")
	logs := filepath.Join(root, "logs")

	env := &HostEnvironment{
		DatabasePath: db,
		LogPath:      logs,
	}

	if err := env.createRuntimeDirectories(); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{db, logs} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", dir)
		}
	}
}

func TestCreateRuntimeDirectoriesPreservesExistingFiles(t *testing.T) {
	root := t.TempDir()
	db := filepath.Join(root, "database")
	logs := filepath.Join(root, "logs")

	if err := os.MkdirAll(db, 0700); err != nil {
		t.Fatal(err)
	}

	marker := filepath.Join(db, "existing.db")
	if err := os.WriteFile(marker, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}

	env := &HostEnvironment{
		DatabasePath: db,
		LogPath:      logs,
	}

	if err := env.createRuntimeDirectories(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "preserve" {
		t.Fatal("existing database content changed")
	}

	info, err := os.Stat(db)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0700 {
		t.Fatalf("existing permissions changed: %o", info.Mode().Perm())
	}
}

func TestCreateRuntimeDirectoriesRejectsEmptyPath(t *testing.T) {
	env := &HostEnvironment{
		DatabasePath: "",
		LogPath:      filepath.Join(t.TempDir(), "logs"),
	}

	if err := env.createRuntimeDirectories(); err == nil {
		t.Fatal("expected error for empty database path")
	}
}

func TestCreateRuntimeDirectoriesRejectsFileAsDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "not-a-directory")

	if err := os.WriteFile(file, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}

	env := &HostEnvironment{
		DatabasePath: file,
		LogPath:      filepath.Join(root, "logs"),
	}

	if err := env.createRuntimeDirectories(); err == nil {
		t.Fatal("expected error when path is a file")
	}
}

func TestCreateRuntimeDirectoriesMissingScionUser(t *testing.T) {
	env := &HostEnvironment{
		DatabasePath: "/var/lib/scion",
		LogPath:      "/var/log/scion",
	}

	if _, err := user.Lookup("scion"); err == nil {
		t.Skip("scion account exists; missing-account test not applicable")
	}

	err := env.createRuntimeDirectories()
	if err == nil {
		t.Fatal("expected error when scion account is missing")
	}

	if !strings.Contains(err.Error(), "SCION service account missing") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPrepareRuntimeDirectorySetsOwnership(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "database")

	original := runtimeDirectoryChown
	t.Cleanup(func() {
		runtimeDirectoryChown = original
	})

	called := false

	runtimeDirectoryChown = func(path string, uid, gid int) error {
		called = true

		if path != dir {
			t.Fatalf("unexpected path: %s", path)
		}

		if uid != 1001 || gid != 1002 {
			t.Fatalf("unexpected ownership: %d:%d", uid, gid)
		}

		return nil
	}

	if err := prepareRuntimeDirectory(dir, 0750, true, 1001, 1002); err != nil {
		t.Fatal(err)
	}

	if !called {
		t.Fatal("ownership function was not called")
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0750 {
		t.Fatalf("unexpected permissions: %o", info.Mode().Perm())
	}
}

func TestPrepareRuntimeDirectoryPreservesExistingOwnership(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "database")

	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}

	original := runtimeDirectoryChown
	t.Cleanup(func() {
		runtimeDirectoryChown = original
	})

	runtimeDirectoryChown = func(path string, uid, gid int) error {
		t.Fatal("ownership must not change for existing directories")
		return nil
	}

	if err := prepareRuntimeDirectory(dir, 0750, true, 1001, 1002); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareRuntimeDirectoryOwnershipFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "database")

	original := runtimeDirectoryChown
	t.Cleanup(func() {
		runtimeDirectoryChown = original
	})

	runtimeDirectoryChown = func(path string, uid, gid int) error {
		return os.ErrPermission
	}

	err := prepareRuntimeDirectory(dir, 0750, true, 1001, 1002)

	if err == nil {
		t.Fatal("expected ownership error")
	}
}

func TestPrepareRuntimeDirectoryCustomPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")

	original := runtimeDirectoryChown
	t.Cleanup(func() {
		runtimeDirectoryChown = original
	})

	runtimeDirectoryChown = func(path string, uid, gid int) error {
		t.Fatal("custom directories must not be chowned")
		return nil
	}

	if err := prepareRuntimeDirectory(dir, 0755, false, -1, -1); err != nil {
		t.Fatal(err)
	}
}
