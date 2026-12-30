package settings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/proc"
	"umbra-factory/internal/store"
)

func newManager(t *testing.T) (*Manager, *store.Store) {
	t.Helper()
	s := store.New(t.TempDir())
	return NewManager(s), s
}

func script(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaults(t *testing.T) {
	m, _ := newManager(t)
	s, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.CLI != agent.Claude || s.Claude.Permission != agent.Automatic || s.OpenCode.Permission != agent.Automatic {
		t.Errorf("got %+v", s)
	}
	p, err := m.LoadProject("p1")
	if err != nil {
		t.Fatal(err)
	}
	if p != (Project{MaxAttempts: 5, TimeoutMinutes: 30, MainBranch: "main"}) {
		t.Errorf("got %+v", p)
	}
}

func TestSaveAndValidate(t *testing.T) {
	m, _ := newManager(t)
	good, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	good.CLI = agent.OpenCode
	good.Claude = agent.Config{Path: "/x/claude", Model: "opus", Permission: agent.Allowlist, AllowedTools: []string{"Bash(npm test *)"}}
	if err := m.Save(good); err != nil {
		t.Fatal(err)
	}

	for name, change := range map[string]func(*Settings){
		"unknown CLI":         func(s *Settings) { s.CLI = "other" },
		"relative path":       func(s *Settings) { s.Claude.Path = "bin/claude" },
		"unknown level":       func(s *Settings) { s.Claude.Permission = "all" },
		"bypass for OpenCode": func(s *Settings) { s.OpenCode.Permission = agent.Bypass },
		"model as a flag":     func(s *Settings) { s.OpenCode.Model = "--auto" },
		"rule as a flag":      func(s *Settings) { s.Claude.AllowedTools = []string{"--model"} },
	} {
		bad := good
		change(&bad)
		if err := m.Save(bad); err == nil {
			t.Errorf("%s was saved", name)
		}
	}
	got, err := m.Load()
	if err != nil || got.CLI != agent.OpenCode || got.Claude.Path != "/x/claude" || got.Claude.AllowedTools[0] != "Bash(npm test *)" {
		t.Errorf("got %+v, %v, want the last good settings", got, err)
	}
}

func TestProjectLimits(t *testing.T) {
	m, _ := newManager(t)
	good := Project{CLI: agent.OpenCode, MaxAttempts: 3, TimeoutMinutes: 10, MainBranch: "trunk", PushBranch: "f/1"}
	if err := m.SaveProject("p1", good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Project{
		{MaxAttempts: 0, TimeoutMinutes: 10, MainBranch: "main"},
		{MaxAttempts: -1, TimeoutMinutes: 10, MainBranch: "main"},
		{MaxAttempts: 101, TimeoutMinutes: 10, MainBranch: "main"},
		{MaxAttempts: 3, TimeoutMinutes: 0, MainBranch: "main"},
		{MaxAttempts: 3, TimeoutMinutes: 1441, MainBranch: "main"},
		{CLI: "other", MaxAttempts: 3, TimeoutMinutes: 10, MainBranch: "main"},
		{MaxAttempts: 3, TimeoutMinutes: 10},
		{MaxAttempts: 3, TimeoutMinutes: 10, MainBranch: "two words"},
		{MaxAttempts: 3, TimeoutMinutes: 10, MainBranch: "main", PushBranch: "--force"},
	} {
		if err := m.SaveProject("p1", bad); err == nil {
			t.Errorf("%+v was saved", bad)
		}
	}
	if got, err := m.LoadProject("p1"); err != nil || got != good {
		t.Errorf("got %+v, %v, want %+v", got, err, good)
	}
	if got, err := m.LoadProject("p2"); err != nil || got.MaxAttempts != 5 {
		t.Errorf("another project got %+v, %v", got, err)
	}
}

func TestProjectFileWithoutBranches(t *testing.T) {
	m, s := newManager(t)
	if err := s.WriteFile("projects/p1/settings.json", []byte(`{"cli":"","maxAttempts":3,"timeoutMinutes":10}`)); err != nil {
		t.Fatal(err)
	}
	want := Project{MaxAttempts: 3, TimeoutMinutes: 10, MainBranch: "main"}
	if got, err := m.LoadProject("p1"); err != nil || got != want {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestBrokenFileIsReported(t *testing.T) {
	m, s := newManager(t)
	if err := s.WriteFile("settings.json", []byte("{")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Load(); err == nil {
		t.Error("Load accepted a broken file")
	}
	if _, err := m.Detect(); err == nil {
		t.Error("Detect accepted a broken file")
	}
	if data, err := os.ReadFile(s.Path("settings.json")); err != nil || string(data) != "{" {
		t.Errorf("the file was changed to %q, %v", data, err)
	}
}

func TestDetect(t *testing.T) {
	bin := t.TempDir()
	script(t, filepath.Join(bin, "claude"), "echo 1.0")
	t.Setenv("PATH", bin)

	m, _ := newManager(t)
	if _, err := m.Detect(); err != nil {
		t.Fatal(err)
	}
	s, err := m.Load()
	if err != nil || s.Claude.Path != filepath.Join(bin, "claude") || s.OpenCode.Path != "" {
		t.Errorf("got %+v, %v", s, err)
	}

	s.Claude.Path = "/chosen/by/hand"
	if err := m.Save(s); err != nil {
		t.Fatal(err)
	}
	if s, err = m.Detect(); err != nil || s.Claude.Path != "/chosen/by/hand" {
		t.Errorf("got %+v, %v, want the path set by hand", s, err)
	}
}

func TestChoose(t *testing.T) {
	bin := t.TempDir()
	m, _ := newManager(t)
	s, err := m.Load()
	if err != nil {
		t.Fatal(err)
	}
	s.OpenCode.Path = script(t, filepath.Join(bin, "opencode"), "echo 2.0")
	if err := m.Save(s); err != nil {
		t.Fatal(err)
	}

	if _, err := m.Choose(context.Background(), "p1"); err == nil || !strings.Contains(err.Error(), "Settings") {
		t.Errorf("no path: got %v, want a message that names Settings", err)
	}
	if err := m.SaveProject("p1", Project{CLI: agent.OpenCode, MaxAttempts: 2, TimeoutMinutes: 7, MainBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Choose(context.Background(), "p1")
	if err != nil || got.CLI != agent.OpenCode || got.Config.Path != s.OpenCode.Path || got.Limits.MaxAttempts != 2 {
		t.Errorf("got %+v, %v", got, err)
	}

	script(t, s.OpenCode.Path, "exit 1")
	if _, err := m.Choose(context.Background(), "p1"); err == nil || !strings.Contains(err.Error(), "Settings") {
		t.Errorf("broken CLI: got %v, want a message that names Settings", err)
	}
}

func TestLoadEnvironment(t *testing.T) {
	home := t.TempDir()
	profile := "echo welcome\nexport PATH=/from/profile:$PATH\nexport UMBRA_TEST='two\nlines = ok'\n"
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
	// t.Setenv restores the values that the call changes.
	for name, value := range map[string]string{"ZDOTDIR": home, "UMBRA_TEST": "", "PATH": "/usr/bin:/bin", "SHLVL": "7", "PWD": "/kept"} {
		t.Setenv(name, value)
	}
	if err := loadEnvironment(context.Background(), "/bin/zsh", 20*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("UMBRA_TEST"); got != "two\nlines = ok" {
		t.Errorf("got %q", got)
	}
	if got := os.Getenv("PATH"); !strings.HasPrefix(got, "/from/profile:") {
		t.Errorf("got PATH %q", got)
	}
	if os.Getenv("SHLVL") != "7" || os.Getenv("PWD") != "/kept" {
		t.Error("variables of the shell itself were taken over")
	}
}

func TestLoadEnvironmentFails(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UMBRA_SECRET", "hunter2")
	hangs := script(t, filepath.Join(dir, "hangs"), "sleep 30")
	if err := loadEnvironment(context.Background(), hangs, 200*time.Millisecond); !errors.Is(err, proc.ErrTimedOut) {
		t.Errorf("got %v, want ErrTimedOut", err)
	}
	broken := script(t, filepath.Join(dir, "broken"), "/usr/bin/env; exit 1")
	err := loadEnvironment(context.Background(), broken, 20*time.Second)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("got %v, want an error without the output", err)
	}
}
