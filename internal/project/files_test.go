package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveEdit(t *testing.T) {
	m := newManager(t)
	p := mustAdd(t, m, newRepo(t))
	path := filepath.Join(p.Path, Folder, BuildFile)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := m.ReadFile(p.ID, BuildFile)
	if err != nil {
		t.Fatal(err)
	}
	result, err := m.SaveFile(p.ID, BuildFile, "new\n", file.Hash)
	if err != nil || !result.Saved {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if got := read(t, path); got != "new\n" {
		t.Errorf("file = %q", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode())
	}
	if result, err = m.SaveFile(p.ID, BuildFile, "newer\n", result.File.Hash); err != nil || !result.Saved {
		t.Errorf("a second save gave %+v, %v", result, err)
	}
}

func TestSaveDetectsOutsideChange(t *testing.T) {
	m := newManager(t)
	p := mustAdd(t, m, newRepo(t))
	path := filepath.Join(p.Path, Folder, BuildFile)
	file, err := m.ReadFile(p.ID, BuildFile)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, "from my editor\n")

	result, err := m.SaveFile(p.ID, BuildFile, "from the app\n", file.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if result.Saved || result.File.Text != "from my editor\n" {
		t.Errorf("result = %+v", result)
	}
	if got := read(t, path); got != "from my editor\n" {
		t.Errorf("file = %q", got)
	}

	if result, err = m.SaveFile(p.ID, BuildFile, "from the app\n", result.File.Hash); err != nil || !result.Saved {
		t.Fatalf("overwrite gave %+v, %v", result, err)
	}
	if got := read(t, path); got != "from the app\n" {
		t.Errorf("file = %q", got)
	}
}

func TestSaveFileThatDoesNotExistYet(t *testing.T) {
	m := newManager(t)
	p := mustAdd(t, m, newRepo(t))
	file, err := m.ReadFile(p.ID, SpecFile)
	if err != nil || file.Exists || file.Hash != "" {
		t.Fatalf("file = %+v, err = %v", file, err)
	}
	if err := os.RemoveAll(filepath.Join(p.Path, Folder)); err != nil {
		t.Fatal(err)
	}
	if result, err := m.SaveFile(p.ID, SpecFile, "spec\n", ""); err != nil || !result.Saved {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if result, err := m.SaveFile(p.ID, SpecFile, "other\n", ""); err != nil || result.Saved {
		t.Errorf("a new file was overwritten: %+v, %v", result, err)
	}
}

func TestSaveFollowsSymbolicLink(t *testing.T) {
	m := newManager(t)
	p := mustAdd(t, m, newRepo(t))
	path, target := filepath.Join(p.Path, Folder, PlanFile), filepath.Join(tempDir(t), "shared.md")
	write(t, target, "shared\n")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	file, err := m.ReadFile(p.ID, PlanFile)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := m.SaveFile(p.ID, PlanFile, "changed\n", file.Hash); err != nil || !result.Saved {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if read(t, target) != "changed\n" {
		t.Error("the linked file was not changed")
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("the symbolic link was replaced")
	}
}

func TestOnlyStepFilesAreReachable(t *testing.T) {
	m := newManager(t)
	p := mustAdd(t, m, newRepo(t))
	for _, name := range []string{"", "other.md", "../main.txt", "/etc/hosts", "./plan.md"} {
		if _, err := m.ReadFile(p.ID, name); err == nil {
			t.Errorf("read %q", name)
		}
		if _, err := m.SaveFile(p.ID, name, "x", ""); err == nil {
			t.Errorf("saved %q", name)
		}
	}
}

func TestBinaryFileIsRefused(t *testing.T) {
	m := newManager(t)
	p := mustAdd(t, m, newRepo(t))
	write(t, filepath.Join(p.Path, Folder, PlanFile), "\xff\xfe\x00")
	if _, err := m.ReadFile(p.ID, PlanFile); err == nil {
		t.Error("no error")
	}
}
