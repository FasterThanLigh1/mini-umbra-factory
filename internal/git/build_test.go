package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func head(t *testing.T, dir string) string {
	t.Helper()
	commit, err := Head(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return commit
}

func TestNewBranch(t *testing.T) {
	dir := newRepo(t)
	start := head(t, dir)
	if err := NewBranch(t.Context(), dir, "factory/1"); err != nil {
		t.Fatal(err)
	}
	if branch, err := Branch(t.Context(), dir); err != nil || branch != "factory/1" {
		t.Errorf("got %q, %v", branch, err)
	}
	write(t, filepath.Join(dir, "a"), "a")
	if err := CommitAll(t.Context(), dir, "work"); err != nil {
		t.Fatal(err)
	}
	if main := strings.TrimSpace(mustRun(t, dir, "rev-parse", "main")); main != start || head(t, dir) == start {
		t.Errorf("main moved, or the branch did not")
	}
	if err := NewBranch(t.Context(), dir, "factory/1"); err == nil {
		t.Error("an existing branch was reused")
	}
}

func TestCommitAll(t *testing.T) {
	dir := newRepo(t)
	write(t, filepath.Join(dir, ".gitignore"), "ignored\n")
	write(t, filepath.Join(dir, "old"), "old")
	if err := CommitAll(t.Context(), dir, "first"); err != nil {
		t.Fatal(err)
	}
	before := head(t, dir)
	write(t, filepath.Join(dir, "ignored"), "x")
	if err := CommitAll(t.Context(), dir, "nothing"); err != nil || head(t, dir) != before {
		t.Errorf("an empty commit was made, or %v", err)
	}

	// Hooks and signing must not keep unfinished work from being saved.
	write(t, filepath.Join(dir, ".git/hooks/pre-commit"), "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(dir, ".git/hooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustRun(t, dir, "config", "commit.gpgsign", "true")
	mustRun(t, dir, "config", "gpg.program", "/usr/bin/false")
	if err := os.Remove(filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "sub/new"), "new")
	if err := CommitAll(t.Context(), dir, "attempt 1"); err != nil {
		t.Fatal(err)
	}
	assertChanges(t, dir)
	if got := mustRun(t, dir, "show", "--name-status", "--format=%s"); got != "attempt 1\n\nD\told\nA\tsub/new\n" {
		t.Errorf("got %q", got)
	}
}

func TestPushBlock(t *testing.T) {
	for _, test := range []struct {
		name    string
		pushURL bool
		config  bool
	}{{"plain", false, false}, {"own push URL", true, false}, {"existing Git settings in the environment", true, true}} {
		dir := newRepo(t)
		remotes := map[string]string{"origin": tempDir(t), "backup.copy": tempDir(t)}
		for name, remote := range remotes {
			mustRun(t, remote, "init", "--quiet", "--bare")
			mustRun(t, dir, "remote", "add", name, remote)
			if test.pushURL {
				mustRun(t, dir, "remote", "set-url", "--push", name, remote)
			}
		}
		if test.config {
			t.Setenv("GIT_CONFIG_COUNT", "1")
			t.Setenv("GIT_CONFIG_KEY_0", "user.nickname")
			t.Setenv("GIT_CONFIG_VALUE_0", "kept")
		}
		block, err := PushBlock(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		git := func(blocked bool, args ...string) (string, error) {
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			if blocked {
				cmd.Env = append(os.Environ(), block...)
			}
			out, err := cmd.CombinedOutput()
			return string(out), err
		}
		for name, remote := range remotes {
			for _, target := range [][]string{{"push", name, "main"}, {"push", "--mirror", name}} {
				if out, err := git(true, target...); err == nil {
					t.Errorf("%s: git %v worked: %s", test.name, target, out)
				}
			}
			if refs := mustRun(t, remote, "for-each-ref"); refs != "" {
				t.Errorf("%s: %s has %s", test.name, name, refs)
			}
			if out, err := git(true, "fetch", name); err != nil {
				t.Errorf("%s: fetch: %v %s", test.name, err, out)
			}
			// Shows that only the block made the pushes fail.
			if out, err := git(false, "push", name, "main"); err != nil {
				t.Errorf("%s: push without the block: %v %s", test.name, err, out)
			}
		}
		if test.config {
			if out, err := git(true, "config", "user.nickname"); err != nil || out != "kept\n" {
				t.Errorf("the earlier setting is gone: %q, %v", out, err)
			}
		}
	}
}
