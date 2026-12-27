package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"umbra-factory/internal/store"
)

// TestMain keeps the tests away from the developer's own Git settings.
func TestMain(m *testing.M) {
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		os.Setenv(key, value)
	}
	os.Exit(m.Run())
}

func idle(string) bool { return false }

func newManager(t *testing.T) *Manager {
	t.Helper()
	return NewManager(store.New(t.TempDir()), idle)
}

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// newRepo returns a clean repository with one commit.
func newRepo(t *testing.T) string {
	t.Helper()
	dir := tempDir(t)
	write(t, filepath.Join(dir, "main.txt"), "hello\n")
	gitOutput(t, dir, "init", "--quiet", "--initial-branch=main")
	gitOutput(t, dir, "add", "--all")
	gitOutput(t, dir, "commit", "--quiet", "--message", "First")
	return dir
}

func mustAdd(t *testing.T, m *Manager, path string) Project {
	t.Helper()
	result, err := m.Add(t.Context(), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Project == nil {
		t.Fatalf("not added, needs %q", result.Need)
	}
	return *result.Project
}

func mustList(t *testing.T, m *Manager) []Project {
	t.Helper()
	projects, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	return projects
}

// breakCommits makes git refuse to commit because it does not know who the user is.
func breakCommits(t *testing.T) {
	t.Helper()
	config := filepath.Join(t.TempDir(), "config")
	write(t, config, "[user]\n\tuseConfigOnly = true\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
}

func TestCreateNewFolder(t *testing.T) {
	m, parent := newManager(t), tempDir(t)
	p, err := m.Create(t.Context(), parent, " My Game ")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "My Game" || p.Path != filepath.Join(parent, "My Game") || p.Missing {
		t.Errorf("unexpected project %+v", p)
	}
	if got := gitOutput(t, p.Path, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("commits = %s, want 1", got)
	}
	if got := gitOutput(t, p.Path, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want clean", got)
	}
	if got := mustList(t, m); len(got) != 1 || got[0] != p {
		t.Errorf("list = %+v", got)
	}
}

func TestCreateRefusesFolderWithContent(t *testing.T) {
	m, parent := newManager(t), tempDir(t)
	write(t, filepath.Join(parent, "game", "notes.txt"), "mine")
	_, err := m.Create(t.Context(), parent, "game")
	if err == nil || !strings.Contains(err.Error(), "Add it as an existing project") {
		t.Fatalf("err = %v", err)
	}
	if exists(filepath.Join(parent, "game", ".git")) || exists(filepath.Join(parent, "game", Folder)) {
		t.Error("the folder was changed")
	}
	if len(mustList(t, m)) != 0 {
		t.Error("the project was listed")
	}
}

func TestCreateRefusesBadNames(t *testing.T) {
	m, parent := newManager(t), tempDir(t)
	for _, name := range []string{"", "  ", ".", "..", ".hidden", "a/b", "../up", "a:b"} {
		if _, err := m.Create(t.Context(), parent, name); err == nil {
			t.Errorf("name %q was accepted", name)
		}
	}
}

func TestCreateWhenGitCannotCommit(t *testing.T) {
	m, parent := newManager(t), tempDir(t)
	breakCommits(t)
	_, err := m.Create(t.Context(), parent, "game")
	if err == nil || !strings.Contains(err.Error(), "user.email") {
		t.Fatalf("err = %v, want git's own message", err)
	}
	if exists(filepath.Join(parent, "game")) {
		t.Error("the new folder was left behind")
	}
	if len(mustList(t, m)) != 0 {
		t.Error("the project was listed")
	}
}

func TestAddExistingRepository(t *testing.T) {
	m, dir := newManager(t), newRepo(t)
	before := gitOutput(t, dir, "rev-parse", "HEAD")
	p := mustAdd(t, m, dir)
	if got := gitOutput(t, dir, "rev-parse", "HEAD"); got != before {
		t.Error("a commit was made")
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want clean", got)
	}
	for _, name := range stepFiles {
		if read(t, filepath.Join(p.Path, Folder, name)) == "" {
			t.Errorf("%s is empty", name)
		}
	}
}

func TestAddAsksBeforeChangingGit(t *testing.T) {
	for _, need := range []Need{NeedRepository, NeedFirstCommit} {
		t.Run(string(need), func(t *testing.T) {
			m, dir := newManager(t), tempDir(t)
			write(t, filepath.Join(dir, "main.txt"), "hello\n")
			if need == NeedFirstCommit {
				gitOutput(t, dir, "init", "--quiet")
			}

			result, err := m.Add(t.Context(), dir, false)
			if err != nil {
				t.Fatal(err)
			}
			if result.Need != need || result.Project != nil {
				t.Fatalf("result = %+v", result)
			}
			if exists(filepath.Join(dir, Folder)) || exists(filepath.Join(dir, ".git")) != (need == NeedFirstCommit) {
				t.Error("the folder was changed before the user confirmed")
			}
			if len(mustList(t, m)) != 0 {
				t.Error("the project was listed before the user confirmed")
			}

			if result, err = m.Add(t.Context(), dir, true); err != nil || result.Project == nil {
				t.Fatalf("result = %+v, err = %v", result, err)
			}
			if got := gitOutput(t, dir, "ls-files"); got != "main.txt" {
				t.Errorf("committed files = %q", got)
			}
			if got := gitOutput(t, dir, "status", "--porcelain"); got != "" {
				t.Errorf("status = %q, want clean", got)
			}
		})
	}
}

func TestAddWhenGitCannotCommitKeepsFiles(t *testing.T) {
	m, dir := newManager(t), tempDir(t)
	write(t, filepath.Join(dir, "main.txt"), "hello\n")
	breakCommits(t)
	if _, err := m.Add(t.Context(), dir, true); err == nil {
		t.Fatal("no error")
	}
	if read(t, filepath.Join(dir, "main.txt")) != "hello\n" {
		t.Error("the user's file changed")
	}
	if exists(filepath.Join(dir, ".git")) {
		t.Error("a repository without commits was left behind")
	}
	if len(mustList(t, m)) != 0 {
		t.Error("the project was listed")
	}
}

func TestAddRefusesSubfolder(t *testing.T) {
	m, dir := newManager(t), newRepo(t)
	write(t, filepath.Join(dir, "sub", "a.txt"), "a")
	_, err := m.Add(t.Context(), filepath.Join(dir, "sub"), true)
	if err == nil || !strings.Contains(err.Error(), dir) {
		t.Fatalf("err = %v, want the repository root named", err)
	}
}

func TestAddSameFolderTwice(t *testing.T) {
	m, dir := newManager(t), newRepo(t)
	first := mustAdd(t, m, dir)
	link := filepath.Join(tempDir(t), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, dir + "/", link} {
		result, err := m.Add(t.Context(), path, false)
		if err != nil {
			t.Fatal(err)
		}
		if !result.AlreadyListed || result.Project == nil || *result.Project != first {
			t.Errorf("adding %s gave %+v", path, result)
		}
	}
	if got := mustList(t, m); len(got) != 1 {
		t.Errorf("list = %+v", got)
	}
}

func TestAddRefusesFile(t *testing.T) {
	m, path := newManager(t), filepath.Join(tempDir(t), "file")
	write(t, path, "x")
	if _, err := m.Add(t.Context(), path, true); err == nil {
		t.Fatal("no error")
	}
}

func TestAddKeepsExistingStepFiles(t *testing.T) {
	m, dir := newManager(t), newRepo(t)
	write(t, filepath.Join(dir, Folder, BuildFile), "my build\n")
	mustAdd(t, m, dir)
	if got := read(t, filepath.Join(dir, Folder, BuildFile)); got != "my build\n" {
		t.Errorf("build.md = %q", got)
	}
	for _, name := range []string{PlanFile, DeployFile} {
		if !exists(filepath.Join(dir, Folder, name)) {
			t.Errorf("%s was not created", name)
		}
	}
}

func TestListSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	first := NewManager(store.New(root), idle)
	a, b := mustAdd(t, first, newRepo(t)), mustAdd(t, first, newRepo(t))
	second := NewManager(store.New(root), idle)
	if got := mustList(t, second); !slices.Equal(got, []Project{a, b}) {
		t.Errorf("list = %+v", got)
	}
}

func TestDamagedListIsNotOverwritten(t *testing.T) {
	s := store.New(t.TempDir())
	if err := s.WriteFile(listFile, []byte("{broken")); err != nil {
		t.Fatal(err)
	}
	m := NewManager(s, idle)
	if _, err := m.List(); err == nil {
		t.Error("List gave no error")
	}
	if _, err := m.Add(t.Context(), newRepo(t), false); err == nil {
		t.Error("Add gave no error")
	}
	if got := read(t, s.Path(listFile)); got != "{broken" {
		t.Errorf("list file = %q", got)
	}
}

func TestRemoveKeepsFolder(t *testing.T) {
	m, dir := newManager(t), newRepo(t)
	gitOutput(t, dir, "branch", "factory/one")
	p := mustAdd(t, m, dir)
	if err := m.Remove(p.ID); err != nil {
		t.Fatal(err)
	}
	if len(mustList(t, m)) != 0 {
		t.Error("still listed")
	}
	if !exists(filepath.Join(dir, "main.txt")) || !exists(filepath.Join(dir, Folder, PlanFile)) {
		t.Error("files were deleted")
	}
	gitOutput(t, dir, "rev-parse", "--verify", "factory/one")

	if again := mustAdd(t, m, dir); again.ID != p.ID {
		t.Error("adding the folder again gave another id")
	}
}

func TestRemoveRefusedWhileActive(t *testing.T) {
	m := NewManager(store.New(t.TempDir()), func(string) bool { return true })
	p := mustAdd(t, m, newRepo(t))
	if err := m.Remove(p.ID); err == nil || !strings.Contains(err.Error(), "Stop it") {
		t.Fatalf("err = %v", err)
	}
	if len(mustList(t, m)) != 1 {
		t.Error("the project was removed")
	}
}

func TestMissingFolder(t *testing.T) {
	m, dir := newManager(t), newRepo(t)
	gone, other := mustAdd(t, m, dir), mustAdd(t, m, newRepo(t))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	got := mustList(t, m)
	if len(got) != 2 || !got[0].Missing || got[1].Missing {
		t.Fatalf("list = %+v", got)
	}
	if _, err := m.ReadFile(gone.ID, PlanFile); err == nil {
		t.Error("a missing project could be read")
	}
	if _, err := m.SaveFile(gone.ID, SpecFile, "text", ""); err == nil || exists(dir) {
		t.Error("saving brought a missing project back")
	}
	if _, err := m.ReadFile(other.ID, PlanFile); err != nil {
		t.Errorf("the other project does not work: %v", err)
	}
}
