package settings

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"umbra-factory/internal/proc"
)

const shellTimeout = 5 * time.Second

// Printed around the variables, because a shell profile can print text of its own.
const marker = "__umbra_factory_environment__"

// LoadEnvironment gives the app the environment of the user's login shell, which every child process
// then inherits. An app opened from Finder otherwise has a short PATH and no exported keys.
// Call it before anything else runs. After an error the environment is unchanged.
func LoadEnvironment(ctx context.Context) error {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	return loadEnvironment(ctx, shell, shellTimeout)
}

func loadEnvironment(ctx context.Context, shell string, timeout time.Duration) error {
	var out strings.Builder
	script := fmt.Sprintf("printf %s; /usr/bin/env -0; printf %s", marker, marker)
	_, err := proc.Run(ctx, proc.Command{
		Path: shell, Args: []string{"-ilc", script}, Stdout: &out, Stderr: io.Discard,
		Timeout: timeout, Grace: 500 * time.Millisecond, LeaveDetached: true,
	})
	if err != nil {
		return fmt.Errorf("read the environment of %s: %w", shell, err)
	}
	// The output can hold secrets, so it must not become part of an error.
	parts := strings.Split(out.String(), marker)
	if len(parts) != 3 {
		return fmt.Errorf("read the environment of %s: unexpected output", shell)
	}
	var errs []error
	for entry := range strings.SplitSeq(parts[1], "\x00") {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || isShellState(name) {
			continue
		}
		if err := os.Setenv(name, value); err != nil {
			errs = append(errs, fmt.Errorf("set %s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// isShellState reports variables that describe the shell itself and are wrong for other processes.
func isShellState(name string) bool {
	switch name {
	case "PWD", "OLDPWD", "SHLVL", "_":
		return true
	}
	return false
}
