package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"

	"umbra-factory/internal/proc"
)

// withoutLogin removes a user name and password or token from a web address.
func withoutLogin(remote string) string {
	address, err := url.Parse(remote)
	if err != nil || (address.Scheme != "https" && address.Scheme != "http") {
		return remote
	}
	address.User = nil
	return address.String()
}

// hostOf returns "" for a remote that is a folder.
func hostOf(remote string) string {
	if address, err := url.Parse(remote); err == nil && address.Host != "" {
		return address.Hostname()
	}
	// The short form of SSH: git@github.com:owner/name.git
	host, _, found := strings.Cut(remote, ":")
	if !found || strings.Contains(host, "/") {
		return ""
	}
	return host[strings.LastIndex(host, "@")+1:]
}

// checkGitHub makes sure that a pull request can be opened, before anything is pushed for it.
func checkGitHub(ctx context.Context, dir, remote string) error {
	host := hostOf(remote)
	if host == "" {
		return fmt.Errorf("A pull request needs a remote on GitHub, but origin is %s", remote)
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return errors.New("A pull request needs the GitHub CLI, which was not found. " +
			"Install it with: brew install gh. Then log in with: gh auth login, and restart the app")
	}
	if _, err := gh(ctx, dir, "auth", "status", "--hostname", host); err != nil {
		return fmt.Errorf("The GitHub CLI cannot use %s. Log in from a terminal with: gh auth login --hostname %s\n%w", host, host, err)
	}
	return nil
}

// pullRequest returns the address of the open pull request between the branches, and opens one if there is none.
func pullRequest(ctx context.Context, dir string, plan Plan) (string, error) {
	out, err := gh(ctx, dir, "pr", "list", "--repo="+plan.Remote, "--head="+plan.PushBranch, "--base="+plan.MainBranch,
		"--state=open", "--json=url,isCrossRepository")
	if err != nil {
		return "", err
	}
	var open []struct {
		URL string `json:"url"`
		// IsCrossRepository means that the branch only has the same name, in somebody's fork.
		IsCrossRepository bool `json:"isCrossRepository"`
	}
	if err := json.Unmarshal([]byte(out), &open); err != nil {
		return "", fmt.Errorf("read the list of pull requests: %w", err)
	}
	for _, request := range open {
		if !request.IsCrossRepository {
			return request.URL, nil
		}
	}
	out, err = gh(ctx, dir, "pr", "create", "--repo="+plan.Remote, "--head="+plan.PushBranch, "--base="+plan.MainBranch,
		"--title="+plan.Title, "--body="+plan.Description)
	if err != nil {
		return "", err
	}
	lines := strings.Fields(out)
	if len(lines) == 0 {
		return "", errors.New("the GitHub CLI did not say where the pull request is")
	}
	return lines[len(lines)-1], nil
}

// gh runs the GitHub CLI with the user's own login, and returns what it prints. It never asks for input.
func gh(ctx context.Context, dir string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	code, err := proc.Run(ctx, proc.Command{
		Path:    "gh",
		Args:    args,
		Dir:     dir,
		Env:     []string{"GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Timeout: timeout,
	})
	if err != nil {
		return "", err
	}
	if code != 0 {
		text := strings.TrimSpace(stderr.String() + stdout.String())
		return "", fmt.Errorf("gh %s %s: %s (exit status %d)", args[0], args[1], text, code)
	}
	return stdout.String(), nil
}
