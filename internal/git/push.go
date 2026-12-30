package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"umbra-factory/internal/proc"
)

var (
	// ErrNoOrigin means that the repository has no remote named origin.
	ErrNoOrigin = errors.New("no remote named origin")
	// ErrBehind means that the remote branch has commits that the pushed commit does not contain.
	ErrBehind = errors.New("the remote branch has newer commits")
)

// CheckBranchName returns an error for the user when Git does not accept the name.
func CheckBranchName(ctx context.Context, name string) error {
	out, err := run(ctx, "", "check-ref-format", "--branch", name)
	if err != nil && !exitedWith(err, 128) {
		return err
	}
	// Git replaces shorthands such as @{-1}, which are not names either.
	if err != nil || strings.TrimSuffix(out, "\n") != name {
		return fmt.Errorf("%q is not a valid branch name", name)
	}
	return nil
}

// OriginURL returns the address that pushes to origin go to, or ErrNoOrigin.
func OriginURL(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "remote", "get-url", "--push", "origin")
	if exitedWith(err, 2) {
		return "", ErrNoOrigin
	}
	return strings.TrimSuffix(out, "\n"), err
}

// Push makes a branch of origin point at the commit. It never forces and never asks for input, and it
// changes no local branch. The error is ErrBehind when commits on the remote would be lost.
func Push(ctx context.Context, dir, commit, branch string, timeout time.Duration) error {
	args := []string{"push", "--porcelain", "--no-follow-tags", "origin", commit + ":refs/heads/" + branch}
	var output bytes.Buffer
	code, err := proc.Run(ctx, proc.Command{
		Path: "git",
		Args: args,
		Dir:  dir,
		// The reason of a refusal is only in the text, so it must be in a known language.
		Env:     []string{"GIT_TERMINAL_PROMPT=0", "LANGUAGE=en"},
		Stdout:  &output,
		Timeout: timeout,
		// Helpers that remember a login may stay.
		LeaveDetached: true,
	})
	if err != nil {
		return err
	}
	if code == 0 {
		return nil
	}
	text := strings.TrimSpace(output.String())
	if strings.Contains(text, "[rejected] (fetch first)") || strings.Contains(text, "[rejected] (non-fast-forward)") {
		return ErrBehind
	}
	return &Error{Args: args, Output: text, Err: fmt.Errorf("exit status %d", code)}
}
