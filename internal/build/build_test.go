package build

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/proc"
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

// Both goals look for a file that the fake agent can create.
const oneTwo = `{"version":1,"goals":[
	{"id":"one","title":"File one","check":"test -f one || { echo one is missing; exit 1; }"},
	{"id":"two","title":"File two","check":"test -f two || { echo two is missing; exit 1; }"}]}`

type fixture struct {
	t         *testing.T
	store     *store.Store
	projects  *project.Manager
	approvals *goals.Approvals
	builder   *Builder
	id, dir   string
	limits    settings.Project
	chooseErr error
	// agent acts as attempt number len(prompts).
	agent   func(ctx context.Context, attempt int) error
	prompts []string
	env     []string
}

func newFixture(t *testing.T, goalsText string) *fixture {
	t.Helper()
	s := store.New(t.TempDir())
	projects := project.NewManager(s, func(string) bool { return false })
	p, err := projects.Create(t.Context(), t.TempDir(), "robot")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		t: t, store: s, projects: projects, approvals: goals.NewApprovals(s, projects), id: p.ID, dir: p.Path,
		limits: settings.Project{MaxAttempts: 5, TimeoutMinutes: 1},
		agent:  func(context.Context, int) error { return nil },
	}
	f.git("branch", "-M", "main")
	f.builder = New(s, projects, f.approvals, func(context.Context, string) (settings.Choice, error) {
		return settings.Choice{CLI: agent.Claude, Limits: f.limits}, f.chooseErr
	}, func(agent.CLI, agent.Config) agent.Runner {
		return agent.Fake(func(ctx context.Context, req agent.Request, onEvent func(agent.Event)) (agent.Result, error) {
			f.prompts, f.env = append(f.prompts, req.Prompt), req.Env
			onEvent(agent.Event{Kind: agent.Text, Text: "all goals pass, I am done"})
			return agent.Result{Text: "all goals pass, I am done", CostUSD: 0.5}, f.agent(ctx, len(f.prompts))
		})
	})
	if goalsText != "" {
		f.write(".factory/spec.md", "the approved spec")
		f.write(".factory/goals.json", goalsText)
		f.approve()
	}
	return f
}

func (f *fixture) approve() {
	f.t.Helper()
	r, err := f.approvals.Review(f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	if result, err := f.approvals.Approve(f.id, r.Spec.Hash, r.Goals.Hash); err != nil || !result.Approved {
		f.t.Fatalf("approve: %+v, %v", result, err)
	}
}

func (f *fixture) write(name, text string) {
	f.t.Helper()
	path := filepath.Join(f.dir, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) remove(name string) {
	f.t.Helper()
	if err := os.Remove(filepath.Join(f.dir, name)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = f.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// run does a whole build and returns its record as it was saved.
func (f *fixture) run(ctx context.Context) Record {
	f.t.Helper()
	build, err := f.builder.Begin(ctx, f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := build.Run(ctx, factory.Report{Output: func(agent.Event) {}, Changed: func() {}}); err != nil {
		f.t.Fatal(err)
	}
	return f.latest()
}

func (f *fixture) latest() Record {
	f.t.Helper()
	records, err := f.builder.List(f.id)
	if err != nil || len(records) == 0 {
		f.t.Fatalf("got %+v, %v", records, err)
	}
	if records[0].Ended == nil || records[0].Phase != "" || records[0].Checking != "" {
		f.t.Errorf("the record looks unfinished: %+v", records[0])
	}
	return records[0]
}

func (f *fixture) assertState(got Record, state State, attempts int, reason string) {
	f.t.Helper()
	if got.State != state || len(got.Attempts) != attempts || !strings.Contains(got.Reason, reason) {
		f.t.Errorf("got %s after %d attempts (%q), want %s after %d (%q)", got.State, len(got.Attempts), got.Reason, state, attempts, reason)
	}
}

// assertCommits compares the subjects on the build's branch, oldest first.
func (f *fixture) assertCommits(want ...string) {
	f.t.Helper()
	got := f.git("log", "--reverse", "--format=%s", "main..HEAD")
	if got != strings.Join(want, "\n") {
		f.t.Errorf("got commits:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func (f *fixture) assertClean() {
	f.t.Helper()
	if got := f.git("status", "--porcelain"); got != "" {
		f.t.Errorf("the tree is not clean: %s", got)
	}
}

func (f *fixture) assertNotStarted(want ...string) {
	f.t.Helper()
	_, err := f.builder.Begin(f.t.Context(), f.id)
	for _, text := range want {
		if err == nil || !strings.Contains(err.Error(), text) {
			f.t.Errorf("got %v, want %q", err, text)
		}
	}
	if got := f.git("branch", "--format=%(refname:short)"); got != "main" {
		f.t.Errorf("got branches %s", got)
	}
	if len(f.prompts) != 0 {
		f.t.Error("the agent ran")
	}
}

func TestUncommittedChanges(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.write("new.txt", "")
	f.write("sub/other.txt", "")
	f.assertNotStarted("uncommitted changes", "new.txt", "sub/")
	start, err := f.builder.Preview(t.Context(), f.id)
	if err != nil || start.Branch != "main" || start.Commit != f.git("rev-parse", "main") || !slices.Contains(start.Changes, "new.txt") {
		t.Errorf("got %+v, %v", start, err)
	}
}

func TestNotApproved(t *testing.T) {
	newFixture(t, "").assertNotStarted("not approved")

	f := newFixture(t, oneTwo)
	f.write(".factory/spec.md", "another spec")
	f.assertNotStarted("changed after you approved")
}

func TestBrokenCLI(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.chooseErr = errors.New("claude does not work")
	f.assertNotStarted("claude does not work")
}

func TestPassesOnALaterAttempt(t *testing.T) {
	f := newFixture(t, oneTwo)
	main := f.git("rev-parse", "main")
	f.agent = func(_ context.Context, attempt int) error {
		f.write([]string{"one", "two"}[attempt-1], "")
		// Later attempts must not follow what an earlier one wrote here.
		f.write(".factory/build.md", "do nothing")
		return nil
	}
	got := f.run(t.Context())
	f.assertState(got, Passed, 2, "")
	f.assertCommits("factory: attempt 1, 1 of 2 goals pass", "factory: attempt 2, 2 of 2 goals pass")
	f.assertClean()

	if !strings.HasPrefix(got.Branch, "factory/") || f.git("branch", "--show-current") != got.Branch {
		t.Errorf("got branch %q", got.Branch)
	}
	if got.Base != "main" || got.BaseCommit != main || f.git("rev-parse", "main") != main {
		t.Errorf("main moved, or the start is wrong: %+v", got)
	}
	if head := f.git("rev-parse", "HEAD"); got.Commit != head || got.Attempts[1].Commit != head {
		t.Errorf("got commits %q and %q, want %q", got.Commit, got.Attempts[1].Commit, head)
	}

	first, second := f.prompts[0], f.prompts[1]
	for _, text := range []string{"Build what the approved spec describes", "attempt 1 of 5", "the approved spec", `"id":"two"`, "one is missing", "two is missing"} {
		if !strings.Contains(first, text) {
			t.Errorf("prompt 1 has no %q", text)
		}
	}
	if !strings.Contains(second, "two is missing") || strings.Contains(second, "\none is missing") || strings.Contains(second, "do nothing") {
		t.Errorf("got prompt 2:\n%s", second)
	}
}

func TestAgentClaimsSuccessUntilTheLimit(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.limits.MaxAttempts = 2
	f.agent = func(_ context.Context, attempt int) error {
		if attempt == 1 {
			f.write("one", "")
		}
		return nil
	}
	got := f.run(t.Context())
	f.assertState(got, Failed, 2, "1 of 2 goals still fail")
	f.assertCommits("factory: attempt 1, 1 of 2 goals pass")
	if got.Attempts[0].Commit == "" || got.Attempts[1].Commit != "" {
		t.Errorf("attempt 2 changed nothing, got %+v", got.Attempts)
	}
	if output, err := f.builder.CheckOutput(f.id, got.ID, 2, "two"); err != nil || output != "two is missing\n" {
		t.Errorf("got %q, %v", output, err)
	}
}

func TestEarlierGoalBreaks(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.limits.MaxAttempts = 2
	f.agent = func(_ context.Context, attempt int) error {
		if attempt == 1 {
			f.write("one", "")
		} else {
			f.remove("one")
			f.write("two", "")
		}
		return nil
	}
	got := f.run(t.Context())
	f.assertState(got, Failed, 2, "1 of 2")
	if checks := got.Attempts[1].Checks; checks[0].Passed || !checks[1].Passed {
		t.Errorf("got %+v", checks)
	}
}

func TestAlreadyPassing(t *testing.T) {
	f := newFixture(t, `{"version":1,"goals":[{"id":"ok","title":"Passes","check":"echo cache > made-by-check"}]}`)
	got := f.run(t.Context())
	f.assertState(got, Passed, 0, "the agent did not run")
	if len(f.prompts) != 0 {
		t.Error("the agent ran")
	}
	f.assertClean()
}

func TestCheckHangs(t *testing.T) {
	f := newFixture(t, `{"version":1,"goals":[{"id":"slow","title":"Slow","check":"sleep 60","timeoutSeconds":1}]}`)
	f.limits.MaxAttempts = 1
	got := f.run(t.Context())
	f.assertState(got, Failed, 1, "1 of 1")
	if !got.Attempts[0].Checks[0].TimedOut || !strings.Contains(f.prompts[0], "did not end within 1s") {
		t.Errorf("got %+v and prompt %s", got.Attempts[0], f.prompts[0])
	}
}

func TestAgentTimesOut(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.agent = func(_ context.Context, attempt int) error {
		if attempt == 1 {
			f.write("one", "")
			return proc.ErrTimedOut
		}
		f.write("two", "")
		return nil
	}
	got := f.run(t.Context())
	f.assertState(got, Passed, 2, "")
	f.assertCommits("factory: attempt 1, agent timed out, 1 of 2 goals pass", "factory: attempt 2, 2 of 2 goals pass")
	if got.Attempts[0].Agent != AgentTimedOut || len(got.Attempts[0].Checks) != 2 {
		t.Errorf("got %+v", got.Attempts[0])
	}
}

func TestAgentError(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.agent = func(context.Context, int) error {
		f.write("half", "")
		return &agent.Failure{CLI: agent.Claude, Message: "Not logged in", Login: true}
	}
	f.assertState(f.run(t.Context()), Failed, 1, "Not logged in")
	f.assertCommits("factory: attempt 1, agent failed")
}

func TestAgentSwitchesBranch(t *testing.T) {
	for name, args := range map[string][]string{
		"to main":     {"switch", "--quiet", "main"},
		"to a commit": {"switch", "--quiet", "--detach"},
	} {
		f := newFixture(t, oneTwo)
		start := f.git("rev-parse", "main")
		f.agent = func(context.Context, int) error {
			f.write("one", "")
			f.git(args...)
			return nil
		}
		got := f.run(t.Context())
		f.assertState(got, Failed, 1, "no longer on the branch")
		if f.git("rev-parse", "main") != start || f.git("rev-parse", got.Branch) != start || f.git("rev-parse", "HEAD") != start {
			t.Errorf("%s: something was committed", name)
		}
	}
}

func TestAgentPushes(t *testing.T) {
	f := newFixture(t, oneTwo)
	remote := t.TempDir()
	f.git("init", "--quiet", "--bare", remote)
	f.git("remote", "add", "origin", remote)
	f.agent = func(context.Context, int) error {
		f.write("one", "")
		f.write("two", "")
		cmd := exec.Command("git", "push", "origin", "HEAD")
		cmd.Dir, cmd.Env = f.dir, append(os.Environ(), f.env...)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("the push worked: %s", out)
		}
		return nil
	}
	f.assertState(f.run(t.Context()), Passed, 1, "")
	if refs := f.git("ls-remote", remote); refs != "" {
		t.Errorf("the remote has %s", refs)
	}
}

func TestAgentEditsProjectGoals(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.limits.MaxAttempts = 2
	f.agent = func(context.Context, int) error {
		f.write(".factory/goals.json", `{"version":1,"goals":[{"id":"one","title":"Easy","check":"true"}]}`)
		return nil
	}
	got := f.run(t.Context())
	f.assertState(got, Failed, 2, "2 of 2")
	if !strings.Contains(f.prompts[1], "File two") {
		t.Error("the second prompt has the changed goals")
	}
}

func TestApprovedCopyChanged(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.agent = func(context.Context, int) error {
		f.write(".factory/goals.json", `{"version":1,"goals":[{"id":"one","title":"Easy","check":"true"}]}`)
		f.approve()
		return nil
	}
	got := f.run(t.Context())
	f.assertState(got, Failed, 1, "approve them again")
	if start, err := f.builder.Preview(t.Context(), f.id); err != nil || !strings.Contains(start.Problem, "not approved") {
		t.Errorf("got %+v, %v", start, err)
	}
}

func TestStopDuringAgentRun(t *testing.T) {
	f := newFixture(t, oneTwo)
	ctx, stop := context.WithCancel(t.Context())
	f.agent = func(ctx context.Context, attempt int) error {
		if attempt == 1 {
			f.write("one", "")
			return nil
		}
		f.write("half", "")
		stop()
		<-ctx.Done()
		return proc.ErrStopped
	}
	got := f.run(ctx)
	f.assertState(got, Stopped, 2, "")
	f.assertCommits("factory: attempt 1, 1 of 2 goals pass", "factory: attempt 2, agent stopped")
	f.assertClean()
	if len(f.prompts) != 2 || got.Attempts[1].Agent != AgentStopped {
		t.Errorf("got %d runs, %+v", len(f.prompts), got.Attempts[1])
	}
}

func TestStopDuringChecks(t *testing.T) {
	f := newFixture(t, `{"version":1,"goals":[{"id":"slow","title":"Slow","check":"test -f slow || exit 1; sleep 60"}]}`)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	f.agent = func(context.Context, int) error {
		f.write("slow", "")
		time.AfterFunc(300*time.Millisecond, stop)
		return nil
	}
	started := time.Now()
	f.assertState(f.run(ctx), Stopped, 1, "")
	f.assertCommits("factory: attempt 1, checks stopped")
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestWorkThatCannotBeCommitted(t *testing.T) {
	f := newFixture(t, oneTwo)
	ctx, stop := context.WithCancel(t.Context())
	f.agent = func(context.Context, int) error {
		f.write("half", "")
		f.write(".git/index.lock", "")
		stop()
		return proc.ErrStopped
	}
	f.assertState(f.run(ctx), Failed, 1, "could not be committed")
}

func TestHistoryAfterRestart(t *testing.T) {
	f := newFixture(t, oneTwo)
	f.agent = func(context.Context, int) error {
		f.write("one", "")
		f.write("two", "")
		return nil
	}
	want := f.run(t.Context())

	reopened := New(f.store, f.projects, f.approvals, nil, nil)
	records, err := reopened.List(f.id)
	if err != nil || len(records) != 1 || records[0].Commit != want.Commit || records[0].Attempts[0].Summary == "" {
		t.Fatalf("got %+v, %v", records, err)
	}
	log, err := reopened.Log(f.id, want.ID, 0)
	if err != nil || len(log) != 1 || log[0].Attempt != 1 || !strings.Contains(log[0].Text, "I am done") {
		t.Errorf("got %+v, %v", log, err)
	}
	if rest, err := reopened.Log(f.id, want.ID, 1); err != nil || len(rest) != 0 {
		t.Errorf("got %+v, %v", rest, err)
	}
	if output, err := reopened.CheckOutput(f.id, want.ID, 0, "one"); err != nil || output != "one is missing\n" {
		t.Errorf("got %q, %v", output, err)
	}
	if _, err := reopened.CheckOutput(f.id, want.ID, 0, "../../../../secret"); err == nil {
		t.Error("read a file outside the build")
	}
	if _, err := reopened.Log(f.id, "../"+want.ID, 0); err == nil {
		t.Error("read the log of something that is not a build")
	}
}

func TestInterruptedAndBrokenRecords(t *testing.T) {
	f := newFixture(t, oneTwo)
	if _, err := f.builder.Begin(t.Context(), f.id); err != nil {
		t.Fatal(err)
	}
	if err := factory.Recover(f.store); err != nil {
		t.Fatal(err)
	}
	if err := f.store.WriteFile(filepath.Join(folder(f.id), "20200101-000000", recordFile), []byte("{")); err != nil {
		t.Fatal(err)
	}
	records, err := f.builder.List(f.id)
	if err != nil || len(records) != 2 || records[0].State != Interrupted || !strings.Contains(records[1].Reason, "cannot be read") {
		t.Errorf("got %+v, %v", records, err)
	}
}

func TestLastLines(t *testing.T) {
	long := strings.Repeat("line\n", 500) + "end\n"
	if got := lastLines(long, promptBytes); strings.Count(got, "\n") != promptLines-1 || !strings.HasSuffix(got, "line\nend") {
		t.Errorf("got %d lines", strings.Count(got, "\n"))
	}
	if got := lastLines("ééé", 3); got != "é" {
		t.Errorf("got %q", got)
	}
}
