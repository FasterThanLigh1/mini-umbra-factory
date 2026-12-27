// Package git is a small wrapper around the git command.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrNoRepository means that a folder is not inside any Git repository.
var ErrNoRepository = errors.New("not a Git repository")

// Error is a git command that failed, with what git printed.
type Error struct {
	Args   []string
	Output string
	Err    error
}

func (e *Error) Error() string {
	if e.Output == "" {
		return fmt.Sprintf("git %s: %v", e.Args[0], e.Err)
	}
	return e.Output
}

func (e *Error) Unwrap() error { return e.Err }

func run(ctx context.Context, dir string, args ...string) (string, error) {
	return runCmd(command(ctx, dir, args...), args)
}

func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	return cmd
}

func runCmd(cmd *exec.Cmd, args []string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		output := strings.TrimSpace(stderr.String())
		if output == "" {
			output = strings.TrimSpace(stdout.String())
		}
		return "", &Error{Args: args, Output: output, Err: err}
	}
	return stdout.String(), nil
}

// exitedWith reports whether git ran and ended with this code, which some commands use to answer "no".
func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}

// Root returns the top folder of the repository that contains dir, or ErrNoRepository.
func Root(ctx context.Context, dir string) (string, error) {
	args := []string{"rev-parse", "--show-toplevel"}
	cmd := command(ctx, dir, args...)
	// Git gives this case no exit code of its own, so the message must be in a known language.
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := runCmd(cmd, args)
	var gitErr *Error
	if errors.As(err, &gitErr) && strings.Contains(gitErr.Output, "not a git repository") {
		return "", ErrNoRepository
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(out, "\n"), nil
}

func HasCommits(ctx context.Context, dir string) (bool, error) {
	_, err := run(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD")
	if exitedWith(err, 1) {
		return false, nil
	}
	return err == nil, err
}

// Branch returns the checked-out branch, or "" when a commit is checked out directly.
func Branch(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if exitedWith(err, 1) {
		return "", nil
	}
	return strings.TrimSuffix(out, "\n"), err
}

// Changes lists the paths with uncommitted changes, including untracked files that are not ignored.
func Changes(ctx context.Context, dir string) ([]string, error) {
	out, err := run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=normal")
	if err != nil {
		return nil, err
	}
	var paths []string
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		if len(fields[i]) < 4 {
			continue
		}
		state, path := fields[i][:2], fields[i][3:]
		paths = append(paths, path)
		// A rename or copy is followed by the path it came from.
		if strings.ContainsAny(state, "RC") {
			i++
		}
	}
	return paths, nil
}

func Init(ctx context.Context, dir string) error {
	_, err := run(ctx, dir, "init", "--quiet")
	return err
}

// FirstCommit commits every file that is not ignored, or an empty commit when there are none.
func FirstCommit(ctx context.Context, dir string) error {
	if _, err := run(ctx, dir, "add", "--all"); err != nil {
		return err
	}
	_, err := run(ctx, dir, "commit", "--quiet", "--allow-empty", "--message", "Initial commit")
	return err
}

// ExcludeLocally hides a folder at the repository root from Git without changing a tracked file.
// It does nothing when the folder is already ignored or holds tracked files.
func ExcludeLocally(ctx context.Context, root, folder string) error {
	tracked, err := run(ctx, root, "ls-files", "--", folder)
	if err != nil || tracked != "" {
		return err
	}
	// The trailing slash lets a folder pattern match before the folder exists.
	_, err = run(ctx, root, "check-ignore", "--quiet", folder+"/")
	if err == nil {
		return nil
	}
	if !exitedWith(err, 1) {
		return err
	}

	out, err := run(ctx, root, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	path := strings.TrimSuffix(out, "\n")
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return appendLine(path, "/"+folder+"/")
}

func appendLine(path, line string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(old) > 0 && !bytes.HasSuffix(old, []byte("\n")) {
		line = "\n" + line
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, err = file.WriteString(line + "\n")
	return errors.Join(err, file.Close())
}

// Head returns the checked-out commit.
func Head(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "rev-parse", "--verify", "HEAD")
	return strings.TrimSuffix(out, "\n"), err
}

// NewBranch creates a branch at the checked-out commit and switches to it.
func NewBranch(ctx context.Context, dir, name string) error {
	_, err := run(ctx, dir, "switch", "--quiet", "--no-track", "--create", name)
	return err
}

// CommitAll commits every change that is not ignored. It does nothing when there is none.
func CommitAll(ctx context.Context, dir, message string) error {
	if _, err := run(ctx, dir, "add", "--all"); err != nil {
		return err
	}
	_, err := run(ctx, dir, "diff", "--cached", "--quiet")
	if err == nil || !exitedWith(err, 1) {
		return err
	}
	// Unfinished work must be saved too, so hooks may not refuse it, and nobody is there to unlock a signing key.
	_, err = run(ctx, dir, "commit", "--quiet", "--no-verify", "--no-gpg-sign", "--message", message)
	return err
}

// PushBlock returns environment variables that make pushes to the configured remotes fail.
// They change no file, and fetching still works.
func PushBlock(ctx context.Context, dir string) ([]string, error) {
	out, err := run(ctx, dir, "remote")
	if err != nil {
		return nil, err
	}
	count := 0
	if value := os.Getenv("GIT_CONFIG_COUNT"); value != "" {
		if count, err = strconv.Atoi(value); err != nil {
			return nil, fmt.Errorf("GIT_CONFIG_COUNT is not a number: %w", err)
		}
	}
	var env []string
	for remote := range strings.Lines(out) {
		key := "remote." + strings.TrimSuffix(remote, "\n") + ".pushurl"
		// The empty value clears the list. Without it, a push URL that the remote already has still works.
		for _, value := range []string{"", "blocked://no-push"} {
			env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", count, key), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", count, value))
			count++
		}
	}
	return append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", count)), nil
}
