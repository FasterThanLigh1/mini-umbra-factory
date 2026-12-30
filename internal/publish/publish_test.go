package publish

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/build"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/project"
	"umbra-factory/internal/settings"
	"umbra-factory/internal/store"
)

func TestMain(m *testing.M) {
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		os.Setenv(key, value)
	}
	os.Exit(m.Run())
}

const (
	passing = `{"version":1,"goals":[{"id":"one","title":"Shows a score","check":"true"}]}`
	failing = `{"version":1,"goals":[{"id":"one","title":"Shows a score","check":"false"}]}`
	address = "https://github.com/me/robot/pull/7"
)

type fixture struct {
	t         *testing.T
	store     *store.Store
	approvals *goals.Approvals
	builder   *build.Builder
	settings  *settings.Manager
	publisher *Publisher
	id, dir   string
	// remote is the folder of the repository behind origin, which has a GitHub address.
	remote string
	// calls is the file where the fake gh writes its arguments.
	calls string
}

// newFixture makes a project whose latest build ended the way the goals say.
func newFixture(t *testing.T, goalsText string) *fixture {
	t.Helper()
	s := store.New(t.TempDir())
	projects := project.NewManager(s, func(string) bool { return false })
	p, err := projects.Create(t.Context(), t.TempDir(), "robot")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		t: t, store: s, approvals: goals.NewApprovals(s, projects), settings: settings.NewManager(s),
		id: p.ID, dir: p.Path, remote: t.TempDir(), calls: filepath.Join(t.TempDir(), "calls"),
	}
	choose := func(context.Context, string) (settings.Choice, error) {
		return settings.Choice{CLI: agent.Claude, Limits: settings.Project{MaxAttempts: 1, TimeoutMinutes: 7}}, nil
	}
	f.builder = build.New(s, projects, f.approvals, choose, func(agent.CLI, agent.Config) agent.Runner {
		return agent.Fake(func(context.Context, agent.Request, func(agent.Event)) (agent.Result, error) {
			return agent.Result{}, nil
		})
	})
	f.publisher = New(s, projects, f.approvals, f.builder, f.settings)

	f.git("init", "--quiet", "--bare", f.remote)
	f.git("remote", "add", "origin", "ssh://git@github.com"+f.remote)
	// Stands for ssh, and runs what git asks the server to run.
	f.git("config", "ssh.variant", "simple")
	f.git("config", "core.sshCommand", f.script("fake-ssh", `for last; do :; done; exec sh -c "$last"`))

	f.write(".factory/spec.md", "intro\n\n# Robot game\n\n## Rules\n")
	f.write(".factory/goals.json", goalsText)
	r, err := f.approvals.Review(f.id)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := f.approvals.Approve(f.id, r.Spec.Hash, r.Goals.Hash); err != nil || !result.Approved {
		t.Fatalf("approve: %+v, %v", result, err)
	}
	run, err := f.builder.Begin(t.Context(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Run(t.Context(), quiet); err != nil {
		t.Fatal(err)
	}
	return f
}

var quiet = factory.Report{Output: func(agent.Event) {}, Changed: func() {}}

func (f *fixture) script(name, text string) string {
	f.t.Helper()
	path := filepath.Join(f.t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+text+"\n"), 0o755); err != nil {
		f.t.Fatal(err)
	}
	return path
}

// gh puts a fake GitHub CLI first on the PATH. The cases are of a shell case statement on the first two arguments.
func (f *fixture) gh(cases string) {
	f.t.Helper()
	path := f.script("gh", `echo "$@" >> "`+f.calls+`"`+"\ncase \"$1 $2\" in\n"+cases+"\nesac")
	f.t.Setenv("PATH", filepath.Dir(path)+":"+os.Getenv("PATH"))
}

func (f *fixture) ghCalls() string {
	data, err := os.ReadFile(f.calls)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f *fixture) branches(mainBranch, pushBranch string) {
	f.t.Helper()
	err := f.settings.SaveProject(f.id, settings.Project{MaxAttempts: 1, TimeoutMinutes: 7, MainBranch: mainBranch, PushBranch: pushBranch})
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) write(name, text string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) git(args ...string) string {
	f.t.Helper()
	return f.gitIn(f.dir, args...)
}

func (f *fixture) gitIn(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// onRemote lists the branches and tags of the remote with their commits.
func (f *fixture) onRemote() string {
	f.t.Helper()
	return f.gitIn(f.remote, "for-each-ref", "--format=%(refname:short) %(objectname)")
}

func (f *fixture) preview() Plan {
	f.t.Helper()
	plan, err := f.publisher.Preview(f.t.Context(), f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	return plan
}

// push pushes what is shown now and returns the stored result.
func (f *fixture) push(ctx context.Context) Result {
	f.t.Helper()
	run, err := f.publisher.Begin(f.t.Context(), f.id, f.preview())
	if err != nil {
		f.t.Fatal(err)
	}
	if err := run.Run(ctx, quiet); err != nil {
		f.t.Fatal(err)
	}
	result, err := f.publisher.Last(f.id)
	if err != nil || result == nil {
		f.t.Fatalf("got %v, %v, want a stored result", result, err)
	}
	return *result
}

// assertRefused expects the reason, and that nothing was pushed or stored.
func (f *fixture) assertRefused(shown Plan, want string) {
	f.t.Helper()
	if _, err := f.publisher.Begin(f.t.Context(), f.id, shown); err == nil || !strings.Contains(err.Error(), want) {
		f.t.Errorf("got %v, want %q", err, want)
	}
	if last, err := f.publisher.Last(f.id); last != nil || err != nil {
		f.t.Errorf("stored %+v, %v", last, err)
	}
	if got := f.onRemote(); got != "" {
		f.t.Errorf("the remote has %q", got)
	}
}

func TestConditions(t *testing.T) {
	t.Run("build failed", func(t *testing.T) {
		f := newFixture(t, failing)
		f.branches("main", "main")
		f.assertRefused(f.preview(), "latest build did not pass")
	})
	t.Run("no build", func(t *testing.T) {
		f := newFixture(t, passing)
		f.branches("main", "main")
		if err := os.RemoveAll(f.store.Path(filepath.Join("projects", f.id, "builds"))); err != nil {
			t.Fatal(err)
		}
		f.assertRefused(f.preview(), "no build that passed")
	})
	t.Run("no push branch", func(t *testing.T) {
		f := newFixture(t, passing)
		f.assertRefused(f.preview(), "No push branch")
	})
	t.Run("no remote", func(t *testing.T) {
		f := newFixture(t, passing)
		f.branches("main", "main")
		f.git("remote", "remove", "origin")
		f.assertRefused(f.preview(), "no remote named origin")
	})
}

func TestPushToMain(t *testing.T) {
	f := newFixture(t, passing)
	f.gh("*) exit 1 ;;")
	f.branches("main", "main")
	passed := f.git("rev-parse", "HEAD")
	f.git("commit", "--allow-empty", "-m", "by hand")
	f.write("new.txt", "")
	before := f.git("for-each-ref", "refs/heads") + f.git("status", "--porcelain", "--branch")

	if plan := f.preview(); plan.PullRequest || plan.Commit != passed || plan.Remote != "ssh://git@github.com"+f.remote {
		t.Errorf("got %+v", plan)
	}
	result := f.push(t.Context())
	if !result.Pushed || result.Error != "" || result.URL != "" || result.Commit != passed || result.Time.IsZero() {
		t.Errorf("got %+v", result)
	}
	if got := f.onRemote(); got != "main "+passed {
		t.Errorf("the remote has %q", got)
	}
	if calls := f.ghCalls(); calls != "" {
		t.Errorf("gh ran: %s", calls)
	}
	if after := f.git("for-each-ref", "refs/heads") + f.git("status", "--porcelain", "--branch"); after != before {
		t.Errorf("the folder changed from %q to %q", before, after)
	}
}

func TestNewPullRequest(t *testing.T) {
	f := newFixture(t, passing)
	f.gh(`"pr list") echo '[{"url":"https://github.com/me/robot/pull/1","isCrossRepository":true}]' ;;
"pr create") echo creating >&2; echo ` + address + ` ;;`)
	f.branches("trunk", "f/1")
	plan := f.preview()
	if !plan.PullRequest || plan.Title != "Robot game" || !strings.Contains(plan.Description, "- Shows a score") {
		t.Errorf("got %+v", plan)
	}
	result := f.push(t.Context())
	if !result.Pushed || result.URL != address || result.Error != "" {
		t.Errorf("got %+v", result)
	}
	if got := f.onRemote(); got != "f/1 "+plan.Commit {
		t.Errorf("the remote has %q", got)
	}
	calls := f.ghCalls()
	for _, want := range []string{
		"auth status --hostname github.com",
		"pr create --repo=" + plan.Remote + " --head=f/1 --base=trunk --title=Robot game --body=Goals that passed:",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("gh ran with %q, want %q", calls, want)
		}
	}
}

func TestPullRequestAlreadyOpen(t *testing.T) {
	f := newFixture(t, passing)
	f.gh(`"pr list") echo '[{"url":"` + address + `","isCrossRepository":false}]' ;;
"pr create") exit 1 ;;`)
	f.branches("main", "f/1")
	if result := f.push(t.Context()); !result.Pushed || result.URL != address || result.Error != "" {
		t.Errorf("got %+v", result)
	}
}

func TestGitHubNotReady(t *testing.T) {
	t.Run("not logged in", func(t *testing.T) {
		f := newFixture(t, passing)
		f.gh(`"auth status") echo not logged in >&2; exit 1 ;;`)
		f.branches("main", "f/1")
		f.assertRefused(f.preview(), "gh auth login")
	})
	t.Run("not installed", func(t *testing.T) {
		f := newFixture(t, passing)
		f.branches("main", "f/1")
		path, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		bin := t.TempDir()
		if err := os.Symlink(path, filepath.Join(bin, "git")); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		if _, err := f.publisher.Begin(t.Context(), f.id, f.preview()); err == nil || !strings.Contains(err.Error(), "brew install gh") {
			t.Errorf("got %v, want how to install it", err)
		}
	})
	t.Run("not on GitHub", func(t *testing.T) {
		f := newFixture(t, passing)
		f.branches("main", "f/1")
		f.git("remote", "set-url", "origin", f.remote)
		f.assertRefused(f.preview(), "remote on GitHub")
	})
}

func TestPullRequestFailsAfterThePush(t *testing.T) {
	f := newFixture(t, passing)
	f.gh(`"pr list") echo '[]' ;;
"pr create") echo no such base >&2; exit 1 ;;`)
	f.branches("main", "f/1")
	result := f.push(t.Context())
	if !result.Pushed || result.URL != "" || !strings.Contains(result.Error, "no such base") {
		t.Errorf("got %+v", result)
	}
}

func TestChangedAfterItWasShown(t *testing.T) {
	f := newFixture(t, passing)
	f.branches("main", "main")
	shown := f.preview()
	f.branches("main", "f/1")
	f.assertRefused(shown, "changed after it was shown")
}

func TestRemoteMovedOn(t *testing.T) {
	f := newFixture(t, passing)
	f.branches("main", "main")
	f.git("commit", "--allow-empty", "-m", "theirs")
	f.git("push", "--quiet", "origin", "HEAD:refs/heads/main")
	before := f.onRemote()
	result := f.push(t.Context())
	if result.Pushed || !strings.Contains(result.Error, "build again") {
		t.Errorf("got %+v", result)
	}
	if after := f.onRemote(); after != before {
		t.Errorf("the remote changed from %q to %q", before, after)
	}
}

func TestStop(t *testing.T) {
	f := newFixture(t, passing)
	f.gh(`"pr list") sleep 60 ;;`)
	f.branches("main", "f/1")
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(2*time.Second, cancel)
	started := time.Now()
	result := f.push(ctx)
	if !result.Pushed || !strings.Contains(result.Error, "stopped") {
		t.Errorf("got %+v", result)
	}
	if took := time.Since(started); took > 30*time.Second {
		t.Errorf("it took %s", took)
	}
}

func TestTitleOfAnotherSpec(t *testing.T) {
	f := newFixture(t, passing)
	f.branches("main", "f/1")
	f.write(".factory/spec.md", "# Next idea\n")
	if got := f.preview().Title; got != "Robot game" {
		t.Errorf("a draft changed the title to %q", got)
	}
	r, err := f.approvals.Review(f.id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.approvals.Approve(f.id, r.Spec.Hash, r.Goals.Hash); err != nil {
		t.Fatal(err)
	}
	if got := f.preview().Title; got != "robot" {
		t.Errorf("got %q, want the project name", got)
	}
}

func TestRemoteAddress(t *testing.T) {
	for remote, want := range map[string][2]string{
		"https://me:secret@github.com/me/robot.git": {"https://github.com/me/robot.git", "github.com"},
		"ssh://git@github.com:22/me/robot.git":      {"ssh://git@github.com:22/me/robot.git", "github.com"},
		"git@github.com:me/robot.git":               {"git@github.com:me/robot.git", "github.com"},
		"/work/robot.git":                           {"/work/robot.git", ""},
		"../a:b/robot.git":                          {"../a:b/robot.git", ""},
	} {
		if got := [2]string{withoutLogin(remote), hostOf(remote)}; got != want {
			t.Errorf("%s: got %q, want %q", remote, got, want)
		}
	}
}
