// Package agent runs the coding CLIs that the user has installed.
package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"umbra-factory/internal/proc"
)

// CLI is a coding tool that the user has installed. Its value is also the name of the command.
type CLI string

const (
	Claude   CLI = "claude"
	OpenCode CLI = "opencode"
)

// Title is the name to show to the user.
func (c CLI) Title() string {
	if c == OpenCode {
		return "OpenCode"
	}
	return "Claude Code"
}

// Permission is what a CLI may do without asking, as nobody can answer during a run.
type Permission string

const (
	// Automatic lets the CLI decide which actions are safe.
	Automatic Permission = "auto"
	// Allowlist permits only what the rules of the CLI allow.
	Allowlist Permission = "allowlist"
	// Bypass skips every permission check. Only Claude Code has it.
	Bypass Permission = "bypass"
)

// Config is how to run one CLI.
type Config struct {
	// Path is absolute, or empty when the CLI was not found.
	Path string `json:"path"`
	// Model is the default of the CLI when empty.
	Model      string     `json:"model"`
	Permission Permission `json:"permission"`
	// AllowedTools are Claude Code rules such as "Bash(npm test *)", used with Allowlist only.
	AllowedTools []string `json:"allowedTools"`
}

func (c Config) Validate(cli CLI) error {
	if c.Path != "" && !filepath.IsAbs(c.Path) {
		return fmt.Errorf("the path of %s must be absolute, starting with /", cli.Title())
	}
	if strings.HasPrefix(c.Model, "-") {
		return fmt.Errorf("the model of %s cannot start with a dash", cli.Title())
	}
	levels := []Permission{Automatic, Allowlist}
	if cli == Claude {
		levels = append(levels, Bypass)
	}
	if !slices.Contains(levels, c.Permission) {
		return fmt.Errorf("%s has no permission level %q", cli.Title(), c.Permission)
	}
	for _, rule := range c.AllowedTools {
		if rule == "" || strings.HasPrefix(rule, "-") {
			return fmt.Errorf("%q is not a tool rule", rule)
		}
	}
	return nil
}

// Find returns the absolute path of a CLI on the PATH, or "" when it is not there.
func Find(cli CLI) (string, error) {
	path, err := exec.LookPath(string(cli))
	if errors.Is(err, exec.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Abs(path)
}

const versionTimeout = 15 * time.Second

// Version runs the CLI's version command, which also shows whether the path works.
func Version(ctx context.Context, path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("the path must be absolute, starting with /")
	}
	var out strings.Builder
	code, err := proc.Run(ctx, proc.Command{
		Path: path, Args: []string{"--version"}, Stdout: &out, Stderr: io.Discard, Timeout: versionTimeout,
	})
	if err != nil {
		return "", err
	}
	version, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
	if code != 0 || version == "" {
		return "", fmt.Errorf("%s --version did not answer with a version (exit code %d)", path, code)
	}
	return version, nil
}
