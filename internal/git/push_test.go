package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newRemote gives the repository an empty origin.
func newRemote(t *testing.T, dir string) string {
	t.Helper()
	remote := tempDir(t)
	mustRun(t, remote, "init", "--quiet", "--bare")
	mustRun(t, dir, "remote", "add", "origin", remote)
	return remote
}

func TestCheckBranchName(t *testing.T) {
	for _, name := range []string{"main", "f/1", "über"} {
		if err := CheckBranchName(t.Context(), name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "-f", "--force", "two words", "a..b", "a:b", "HEAD", "@{-1}", "end/"} {
		if err := CheckBranchName(t.Context(), name); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}

func TestOriginURL(t *testing.T) {
	dir := newRepo(t)
	if _, err := OriginURL(t.Context(), dir); !errors.Is(err, ErrNoOrigin) {
		t.Errorf("got %v, want ErrNoOrigin", err)
	}
	remote := newRemote(t, dir)
	if got, err := OriginURL(t.Context(), dir); err != nil || got != remote {
		t.Errorf("got %q, %v, want %q", got, err, remote)
	}
}

func TestPushOnlyTheCommit(t *testing.T) {
	dir := newRepo(t)
	remote := newRemote(t, dir)
	commit := head(t, dir)
	mustRun(t, dir, "commit", "--allow-empty", "-m", "later")
	mustRun(t, dir, "tag", "-a", "v1", "-m", "v1", commit)
	mustRun(t, dir, "config", "push.followTags", "true")
	write(t, filepath.Join(dir, "new.txt"), "x")
	before := mustRun(t, dir, "for-each-ref", "refs/heads") + mustRun(t, dir, "status", "--porcelain")

	// A second push of the same commit changes nothing.
	for range 2 {
		if err := Push(t.Context(), dir, commit, "f/1", time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if got := mustRun(t, remote, "for-each-ref", "--format=%(refname) %(objectname)"); got != "refs/heads/f/1 "+commit+"\n" {
		t.Errorf("the remote has %q", got)
	}
	if after := mustRun(t, dir, "for-each-ref", "refs/heads") + mustRun(t, dir, "status", "--porcelain"); after != before {
		t.Errorf("the folder changed from %q to %q", before, after)
	}
}

func TestPushRefusedWhenTheRemoteMovedOn(t *testing.T) {
	dir := newRepo(t)
	remote := newRemote(t, dir)
	first := head(t, dir)
	mustRun(t, dir, "commit", "--allow-empty", "-m", "theirs")
	theirs := head(t, dir)
	if err := Push(t.Context(), dir, theirs, "main", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := Push(t.Context(), dir, first, "main", time.Minute); !errors.Is(err, ErrBehind) {
		t.Errorf("known commits: got %v, want ErrBehind", err)
	}

	other := newRepo(t)
	mustRun(t, other, "remote", "add", "origin", remote)
	mustRun(t, other, "commit", "--allow-empty", "-m", "unrelated")
	if err := Push(t.Context(), other, head(t, other), "main", time.Minute); !errors.Is(err, ErrBehind) {
		t.Errorf("unknown commits: got %v, want ErrBehind", err)
	}
	if got := strings.TrimSpace(mustRun(t, remote, "rev-parse", "main")); got != theirs {
		t.Errorf("the remote moved to %s", got)
	}
}

func TestPushShowsWhatGitSays(t *testing.T) {
	dir := newRepo(t)
	newRemote(t, dir)
	hook := filepath.Join(dir, ".git", "hooks", "pre-push")
	write(t, hook, "#!/bin/sh\necho tests are red >&2\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	err := Push(t.Context(), dir, head(t, dir), "main", time.Minute)
	if err == nil || !strings.Contains(err.Error(), "tests are red") {
		t.Errorf("got %v, want the message of the hook", err)
	}
}
