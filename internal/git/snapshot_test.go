package git

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func snapshot(t *testing.T, dir string) Snapshot {
	t.Helper()
	s, err := TakeSnapshot(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestChangedSince(t *testing.T) {
	dir := newRepo(t)
	file := func(name string) string { return filepath.Join(dir, name) }
	write(t, file(".gitignore"), "ignored\n")
	for _, name := range []string{"kept", "edited", "deleted", "undone", "committed"} {
		write(t, file(name), "old")
	}
	if err := CommitAll(t.Context(), dir, "files"); err != nil {
		t.Fatal(err)
	}
	// These changes are the user's own and were there before.
	for _, name := range []string{"dirty", "dirty again", "undone"} {
		write(t, file(name), "mine")
	}

	before := snapshot(t, dir)
	if got, err := snapshot(t, dir).ChangedSince(t.Context(), dir, before); err != nil || len(got) != 0 {
		t.Errorf("without a change: got %q, %v", got, err)
	}

	write(t, file("committed"), "new")
	mustRun(t, dir, "commit", "--quiet", "--message", "by the agent", "committed")
	write(t, file("edited"), "new")
	write(t, file("dirty again"), "new")
	write(t, file("undone"), "old")
	write(t, file("sub/é new"), "new")
	write(t, file("ignored"), "new")
	if err := os.Remove(file("deleted")); err != nil {
		t.Fatal(err)
	}
	got, err := snapshot(t, dir).ChangedSince(t.Context(), dir, before)
	want := []string{"committed", "deleted", "dirty again", "edited", "sub/é new", "undone"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

func TestChangedSinceTheFirstCommit(t *testing.T) {
	dir := tempDir(t)
	mustRun(t, dir, "init", "--quiet")
	before := snapshot(t, dir)
	write(t, filepath.Join(dir, "a"), "a")
	if err := FirstCommit(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	got, err := snapshot(t, dir).ChangedSince(t.Context(), dir, before)
	if err != nil || !slices.Equal(got, []string{"a"}) {
		t.Errorf("got %q, %v", got, err)
	}
}
