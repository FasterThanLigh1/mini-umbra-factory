package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type record struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

func newStore(t *testing.T) *Store {
	t.Helper()
	return New(filepath.Join(t.TempDir(), "app"))
}

func assertPerm(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s has mode %o, want %o", path, got, want)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	s := newStore(t)
	for _, want := range []record{{"first", 1}, {"second", 2}} {
		if err := s.WriteJSON("projects/p1/build.json", want); err != nil {
			t.Fatal(err)
		}
		var got record
		if err := s.ReadJSON("projects/p1/build.json", &got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}

	assertPerm(t, s.Path(""), 0o700)
	assertPerm(t, s.Path("projects/p1"), 0o700)
	assertPerm(t, s.Path("projects/p1/build.json"), 0o600)

	files, err := os.ReadDir(s.Path("projects/p1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Errorf("temporary files were left behind: %v", files)
	}
}

func TestReadJSONErrors(t *testing.T) {
	s := newStore(t)
	var got record
	if err := s.ReadJSON("missing.json", &got); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: got %v, want fs.ErrNotExist", err)
	}
	if err := s.WriteFile("broken.json", []byte("{")); err != nil {
		t.Fatal(err)
	}
	if err := s.ReadJSON("broken.json", &got); err == nil || !strings.Contains(err.Error(), "broken.json") {
		t.Errorf("broken file: got %v, want an error naming the file", err)
	}
}

func TestFailedWriteKeepsOldContent(t *testing.T) {
	s := newStore(t)
	if err := s.WriteJSON("a.json", record{"old", 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteJSON("a.json", func() {}); err == nil {
		t.Fatal("a value that is not JSON was written")
	}
	var got record
	if err := s.ReadJSON("a.json", &got); err != nil || got.Name != "old" {
		t.Errorf("got %+v, %v", got, err)
	}

	// A folder cannot be replaced by a file, so the rename fails after the temporary file was written.
	if err := os.MkdirAll(s.Path("dir/child"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteFile("dir", []byte("x")); err == nil {
		t.Fatal("a folder was replaced by a file")
	}
	leftover, err := filepath.Glob(s.Path(".dir.tmp-*"))
	if err != nil || len(leftover) != 0 {
		t.Errorf("temporary files left behind: %v, %v", leftover, err)
	}
}

func TestLog(t *testing.T) {
	s := newStore(t)
	if entries, err := s.ReadLog("log.jsonl"); err != nil || len(entries) != 0 {
		t.Fatalf("missing log: got %v, %v", entries, err)
	}

	log, err := s.OpenLog("log.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for n := range 50 {
		wg.Go(func() {
			if err := log.Append(record{"line\nbreak", n}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := s.ReadLog("log.jsonl")
	if err != nil || len(entries) != 50 {
		t.Fatalf("got %d entries, %v, want 50", len(entries), err)
	}
	assertPerm(t, s.Path("log.jsonl"), 0o600)
}

func TestLogAfterCrash(t *testing.T) {
	s := newStore(t)
	if err := s.WriteFile("log.jsonl", []byte("{\"n\":1}\n{\"n\":2,\"na")); err != nil {
		t.Fatal(err)
	}
	log, err := s.OpenLog("log.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(record{"after", 3}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := s.ReadLog("log.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || string(entries[0]) != `{"n":1}` || !strings.Contains(string(entries[1]), "after") {
		t.Errorf("got %s", entries)
	}
}
