package git

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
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

func mustRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := run(t.Context(), dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := tempDir(t)
	mustRun(t, dir, "init", "--quiet", "--initial-branch=main")
	if err := FirstCommit(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func assertChanges(t *testing.T, dir string, want ...string) {
	t.Helper()
	got, err := Changes(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("changes are %q, want %q", got, want)
	}
}

func TestRoot(t *testing.T) {
	repo := newRepo(t)
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, sub} {
		if got, err := Root(t.Context(), dir); err != nil || got != repo {
			t.Errorf("Root(%s) = %q, %v, want %q", dir, got, err, repo)
		}
	}
	if _, err := Root(t.Context(), tempDir(t)); !errors.Is(err, ErrNoRepository) {
		t.Errorf("plain folder: got %v, want ErrNoRepository", err)
	}
	if _, err := Root(t.Context(), filepath.Join(repo, "missing")); err == nil || errors.Is(err, ErrNoRepository) {
		t.Errorf("missing folder: got %v, want another error", err)
	}
}

func TestFirstCommit(t *testing.T) {
	dir := tempDir(t)
	write(t, filepath.Join(dir, "main.go"), "package main\n")
	write(t, filepath.Join(dir, ".gitignore"), "secret\n")
	write(t, filepath.Join(dir, "secret"), "x")
	if err := Init(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if has, err := HasCommits(t.Context(), dir); err != nil || has {
		t.Fatalf("new repository: HasCommits = %v, %v", has, err)
	}
	if err := FirstCommit(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if has, err := HasCommits(t.Context(), dir); err != nil || !has {
		t.Fatalf("after the commit: HasCommits = %v, %v", has, err)
	}
	if got := mustRun(t, dir, "ls-files"); got != ".gitignore\nmain.go\n" {
		t.Errorf("committed files are %q", got)
	}
	assertChanges(t, dir)
}

func TestFirstCommitShowsGitMessage(t *testing.T) {
	dir := tempDir(t)
	mustRun(t, dir, "init", "--quiet")
	mustRun(t, dir, "config", "user.useConfigOnly", "true")
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	err := FirstCommit(t.Context(), dir)
	if err == nil || !strings.Contains(err.Error(), "user.email") {
		t.Errorf("got %v, want Git's message about user.email", err)
	}
}

func TestBranch(t *testing.T) {
	repo := newRepo(t)
	if got, err := Branch(t.Context(), repo); err != nil || got != "main" {
		t.Errorf("got %q, %v, want main", got, err)
	}
	mustRun(t, repo, "checkout", "--quiet", "--detach")
	if got, err := Branch(t.Context(), repo); err != nil || got != "" {
		t.Errorf("detached: got %q, %v, want an empty name", got, err)
	}
}

func TestChanges(t *testing.T) {
	repo := newRepo(t)
	assertChanges(t, repo)

	write(t, filepath.Join(repo, "old name"), strings.Repeat("same content\n", 10))
	write(t, filepath.Join(repo, "edited"), "1")
	mustRun(t, repo, "add", "--all")
	mustRun(t, repo, "commit", "--quiet", "--message", "files")

	mustRun(t, repo, "mv", "old name", "new näme")
	write(t, filepath.Join(repo, "edited"), "2")
	write(t, filepath.Join(repo, "untracked"), "3")
	assertChanges(t, repo, "edited", "new näme", "untracked")
}

func TestExcludeLocally(t *testing.T) {
	exclude := func(t *testing.T, repo string) {
		t.Helper()
		// Twice, because opening a project again must not add a second line.
		for range 2 {
			if err := ExcludeLocally(t.Context(), repo, ".factory"); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("hides the folder once", func(t *testing.T) {
		repo := newRepo(t)
		path := filepath.Join(repo, ".git", "info", "exclude")
		write(t, path, "mine")
		exclude(t, repo)
		write(t, filepath.Join(repo, ".factory", "plan.md"), "x")
		assertChanges(t, repo)
		if got, err := os.ReadFile(path); err != nil || string(got) != "mine\n/.factory/\n" {
			t.Errorf("exclude file is %q, %v", got, err)
		}
	})

	t.Run("leaves an ignored folder alone", func(t *testing.T) {
		repo := newRepo(t)
		path := filepath.Join(repo, ".git", "info", "exclude")
		write(t, path, "")
		write(t, filepath.Join(repo, ".gitignore"), ".factory/\n")
		exclude(t, repo)
		if got, err := os.ReadFile(path); err != nil || len(got) != 0 {
			t.Errorf("exclude file is %q, %v", got, err)
		}
	})

	t.Run("leaves a tracked folder alone", func(t *testing.T) {
		repo := newRepo(t)
		write(t, filepath.Join(repo, ".factory", "plan.md"), "x")
		mustRun(t, repo, "add", "--all")
		mustRun(t, repo, "commit", "--quiet", "--message", "track it")
		exclude(t, repo)
		write(t, filepath.Join(repo, ".factory", "build.md"), "x")
		assertChanges(t, repo, ".factory/build.md")
	})

	t.Run("works in a linked worktree", func(t *testing.T) {
		repo := newRepo(t)
		tree := filepath.Join(tempDir(t), "tree")
		mustRun(t, repo, "worktree", "add", "--quiet", tree)
		exclude(t, tree)
		write(t, filepath.Join(tree, ".factory", "plan.md"), "x")
		assertChanges(t, tree)
	})
}
