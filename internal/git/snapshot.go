package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Snapshot is the state of a working tree, to find out later which files changed. Ignored files are not in it.
type Snapshot struct {
	// head is empty when there are no commits.
	head string
	// files maps every path with uncommitted changes to its content.
	files map[string]string
}

func TakeSnapshot(ctx context.Context, dir string) (Snapshot, error) {
	s := Snapshot{files: map[string]string{}}
	hasCommits, err := HasCommits(ctx, dir)
	if err != nil {
		return Snapshot{}, err
	}
	if hasCommits {
		if s.head, err = Head(ctx, dir); err != nil {
			return Snapshot{}, err
		}
	}
	out, err := run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return Snapshot{}, err
	}
	for _, field := range split(out) {
		if len(field) < 4 {
			continue
		}
		path := field[3:]
		if s.files[path], err = fingerprint(filepath.Join(dir, path)); err != nil {
			return Snapshot{}, err
		}
	}
	return s, nil
}

// ChangedSince lists the paths that differ from an earlier snapshot, sorted.
func (s Snapshot) ChangedSince(ctx context.Context, dir string, before Snapshot) ([]string, error) {
	var paths []string
	for path, content := range s.files {
		if old, known := before.files[path]; !known || old != content {
			paths = append(paths, path)
		}
	}
	for path := range before.files {
		if _, known := s.files[path]; !known {
			paths = append(paths, path)
		}
	}
	if s.head != before.head && s.head != "" {
		args := []string{"diff", "--name-only", "-z", "--no-renames", before.head, s.head}
		if before.head == "" {
			args = []string{"ls-tree", "-r", "-z", "--name-only", s.head}
		}
		out, err := run(ctx, dir, args...)
		if err != nil {
			return nil, err
		}
		paths = append(paths, split(out)...)
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

func split(out string) []string {
	if out == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
}

func fingerprint(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "deleted", nil
	}
	if err != nil {
		return "", err
	}
	mode := info.Mode().String()
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		return mode + target, err
	}
	if !info.Mode().IsRegular() {
		// Such as a repository inside this one, which Git lists as a folder.
		return mode, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return "", err
	}
	return mode + hex.EncodeToString(sum.Sum(nil)), nil
}
