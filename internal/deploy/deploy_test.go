package deploy

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/build"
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

const (
	passing = `{"version":1,"goals":[{"id":"one","title":"One","check":"true"}]}`
	failing = `{"version":1,"goals":[{"id":"one","title":"One","check":"false"}]}`
)

type fixture struct {
	t         *testing.T
	store     *store.Store
	projects  *project.Manager
	approvals *goals.Approvals
	builder   *build.Builder
	deployer  *Deployer
	id, dir   string
	// agent stands for the agent of a deploy.
	agent    func(ctx context.Context) error
	requests []agent.Request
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
		t: t, store: s, projects: projects, approvals: goals.NewApprovals(s, projects), id: p.ID, dir: p.Path,
		agent: func(context.Context) error { return nil },
	}
	choose := func(context.Context, string) (settings.Choice, error) {
		return settings.Choice{CLI: agent.Claude, Limits: settings.Project{MaxAttempts: 1, TimeoutMinutes: 7}}, nil
	}
	f.builder = build.New(s, projects, f.approvals, choose, func(agent.CLI, agent.Config) agent.Runner {
		return agent.Fake(func(context.Context, agent.Request, func(agent.Event)) (agent.Result, error) {
			return agent.Result{}, nil
		})
	})
	f.deployer = New(s, projects, f.approvals, f.builder, choose, func(agent.CLI, agent.Config) agent.Runner {
		return agent.Fake(func(ctx context.Context, req agent.Request, onEvent func(agent.Event)) (agent.Result, error) {
			f.requests = append(f.requests, req)
			onEvent(agent.Event{Kind: agent.Text, Text: "copied two files"})
			return agent.Result{Text: "copied two files", CostUSD: 0.5}, f.agent(ctx)
		})
	})
	f.write(".factory/deploy.md", "copy it to the server")
	f.write(".factory/spec.md", "the spec")
	f.approve(goalsText)
	f.build()
	return f
}

func (f *fixture) approve(goalsText string) {
	f.t.Helper()
	f.write(".factory/goals.json", goalsText)
	r, err := f.approvals.Review(f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	if result, err := f.approvals.Approve(f.id, r.Spec.Hash, r.Goals.Hash); err != nil || !result.Approved {
		f.t.Fatalf("approve: %+v, %v", result, err)
	}
}

func (f *fixture) build() {
	f.t.Helper()
	run, err := f.builder.Begin(f.t.Context(), f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := run.Run(f.t.Context(), factory.Report{Output: func(agent.Event) {}, Changed: func() {}}); err != nil {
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
	cmd := exec.Command("git", args...)
	cmd.Dir = f.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) preview() Plan {
	f.t.Helper()
	plan, err := f.deployer.Preview(f.t.Context(), f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	return plan
}

// run approves what is shown now, runs it, and returns the record as it was saved.
func (f *fixture) run(ctx context.Context) Record {
	f.t.Helper()
	plan := f.preview()
	deploy, err := f.deployer.Begin(ctx, f.id, plan.Instructions.Hash, plan.Commit)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := deploy.Run(ctx, factory.Report{Output: func(agent.Event) {}, Changed: func() {}}); err != nil {
		f.t.Fatal(err)
	}
	records := f.list()
	if len(records) == 0 || records[0].Ended == nil {
		f.t.Fatalf("got %+v, want a finished record", records)
	}
	return records[0]
}

func (f *fixture) list() []Record {
	f.t.Helper()
	records, err := f.deployer.List(f.id)
	if err != nil {
		f.t.Fatal(err)
	}
	return records
}

// assertRefused approves what is shown now and expects the reason instead of a run.
func (f *fixture) assertRefused(want ...string) {
	f.t.Helper()
	plan := f.preview()
	f.assertNotBegun(plan.Instructions.Hash, plan.Commit, want...)
	if plan.Problem == "" {
		f.t.Error("the preview shows no problem")
	}
}

func (f *fixture) assertNotBegun(hash, commit string, want ...string) {
	f.t.Helper()
	_, err := f.deployer.Begin(f.t.Context(), f.id, hash, commit)
	for _, text := range want {
		if err == nil || !strings.Contains(err.Error(), text) {
			f.t.Errorf("got %v, want %q", err, text)
		}
	}
	if len(f.requests) != 0 || len(f.list()) != 0 {
		f.t.Error("something ran or was recorded")
	}
}

func TestLatestBuildFailed(t *testing.T) {
	f := newFixture(t, failing)
	f.assertRefused("latest build did not pass")
}

func TestOnlyTheLatestBuildCounts(t *testing.T) {
	f := newFixture(t, passing)
	f.approve(failing)
	// Two builds in one second would want the same branch.
	f.git("branch", "-m", "factory/first")
	records, err := f.builder.List(f.id)
	if err != nil {
		t.Fatal(err)
	}
	old := f.store.Path(filepath.Join("projects", f.id, "builds"))
	if err := os.Rename(filepath.Join(old, records[0].ID), filepath.Join(old, "20200101-000000")); err != nil {
		t.Fatal(err)
	}
	f.build()
	f.assertRefused("latest build did not pass")
}

func TestNoBuildYet(t *testing.T) {
	f := newFixture(t, passing)
	if err := os.RemoveAll(f.store.Path(filepath.Join("projects", f.id, "builds"))); err != nil {
		t.Fatal(err)
	}
	f.assertRefused("no build that passed")
}

func TestCodeChangedAfterPassing(t *testing.T) {
	f := newFixture(t, passing)
	passed := f.git("rev-parse", "--short=7", "HEAD")
	f.write("new.txt", "")
	f.assertRefused("uncommitted changes", passed, "new.txt")
	f.git("add", "new.txt")
	f.git("commit", "-m", "by hand")
	f.assertRefused("not checked out", passed)
}

func TestSpecChangedAfterPassing(t *testing.T) {
	f := newFixture(t, passing)
	f.write(".factory/spec.md", "another spec")
	f.assertRefused("spec or goals changed")
	// A new approval does not make the old build count for the new spec.
	f.approve(passing)
	f.assertRefused("spec or goals changed")
	f.write(".factory/spec.md", "the spec")
	f.approve(passing)
	if plan := f.preview(); plan.Problem != "" {
		t.Errorf("the approved spec is that of the build again, but got %q", plan.Problem)
	}
}

func TestEmptyInstructions(t *testing.T) {
	f := newFixture(t, passing)
	f.write(".factory/deploy.md", " \n")
	f.assertRefused("deploy.md is missing or empty")
}

func TestApprove(t *testing.T) {
	f := newFixture(t, passing)
	plan := f.preview()
	if plan.Problem != "" || plan.Instructions.Text != "copy it to the server" || plan.Commit != f.git("rev-parse", "HEAD") || plan.Branch != f.git("branch", "--show-current") {
		t.Errorf("got %+v", plan)
	}
	before := f.git("log", "--all", "--format=%H %D")
	// Nothing that happens to the file after Approve changes what is recorded.
	f.agent = func(context.Context) error {
		f.write(".factory/deploy.md", "something else")
		return nil
	}
	got := f.run(t.Context())

	if len(f.requests) != 1 {
		t.Fatalf("the agent ran %d times", len(f.requests))
	}
	req := f.requests[0]
	if !strings.Contains(req.Prompt, "\ncopy it to the server\n") || !strings.Contains(req.Prompt, plan.Commit) {
		t.Errorf("got prompt %s", req.Prompt)
	}
	if req.Folder != f.dir || req.Timeout.Minutes() != 7 || req.EditOnly != "" || len(req.Env) != 0 {
		t.Errorf("got request %+v", req)
	}
	if got.State != Finished || got.Summary != "copied two files" || got.CostUSD != 0.5 || got.Commit != plan.Commit || got.Branch != plan.Branch || got.Approved.IsZero() {
		t.Errorf("got %+v", got)
	}
	if text, err := f.deployer.Instructions(f.id, got.ID); err != nil || text != "copy it to the server" {
		t.Errorf("got instructions %q, %v", text, err)
	}
	entries, err := f.deployer.Log(f.id, got.ID, 0)
	if err != nil || len(entries) != 1 || entries[0].Text != "copied two files" {
		t.Errorf("got log %+v, %v", entries, err)
	}
	if entries, err := f.deployer.Log(f.id, got.ID, 1); err != nil || len(entries) != 0 {
		t.Errorf("got log %+v, %v after the entries that are known", entries, err)
	}
	if after := f.git("log", "--all", "--format=%H %D"); after != before {
		t.Errorf("the repository changed from\n%s\nto\n%s", before, after)
	}
}

func TestInstructionsChanged(t *testing.T) {
	f := newFixture(t, passing)
	shown := f.preview()
	f.write(".factory/deploy.md", "delete the server")
	f.assertNotBegun(shown.Instructions.Hash, shown.Commit, "deploy.md changed")
	if got := f.preview().Instructions.Text; got != "delete the server" {
		t.Errorf("got %q, want the new instructions", got)
	}
}

func TestCommitChangedAfterItWasShown(t *testing.T) {
	f := newFixture(t, passing)
	f.assertNotBegun(f.preview().Instructions.Hash, "0123456789", "Another commit")
}

func TestDeployAgain(t *testing.T) {
	f := newFixture(t, passing)
	first := f.run(t.Context())
	second := f.run(t.Context())
	if records := f.list(); len(records) != 2 || first.ID == second.ID || records[0].ID != second.ID {
		t.Errorf("got %+v, want two records, newest first", records)
	}
}

func TestAgentFails(t *testing.T) {
	for _, test := range []struct {
		err    error
		state  State
		reason string
	}{
		{errors.New("the server is down"), Failed, "the server is down"},
		{proc.ErrTimedOut, Failed, "time limit of 7 minutes"},
		{proc.ErrStopped, Stopped, ""},
	} {
		f := newFixture(t, passing)
		f.agent = func(context.Context) error { return test.err }
		got := f.run(t.Context())
		if got.State != test.state || !strings.Contains(got.Reason, test.reason) || len(f.requests) != 1 {
			t.Errorf("%v: got %+v after %d runs", test.err, got, len(f.requests))
		}
		if entries, err := f.deployer.Log(f.id, got.ID, 0); err != nil || len(entries) != 1 {
			t.Errorf("%v: got log %+v, %v", test.err, entries, err)
		}
	}
}

func TestStop(t *testing.T) {
	f := newFixture(t, passing)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	f.agent = func(ctx context.Context) error {
		stop()
		<-ctx.Done()
		return proc.ErrStopped
	}
	if got := f.run(ctx); got.State != Stopped || got.Ended == nil {
		t.Errorf("got %+v", got)
	}
}

func TestInterrupted(t *testing.T) {
	f := newFixture(t, passing)
	plan := f.preview()
	if _, err := f.deployer.Begin(t.Context(), f.id, plan.Instructions.Hash, plan.Commit); err != nil {
		t.Fatal(err)
	}
	if err := factory.Recover(f.store); err != nil {
		t.Fatal(err)
	}
	if records := f.list(); len(records) != 1 || records[0].State != Interrupted || records[0].Commit != plan.Commit {
		t.Errorf("got %+v", records)
	}
}

func TestRecordsStayInTheirFolder(t *testing.T) {
	f := newFixture(t, passing)
	for _, id := range []string{"", "..", "../builds", "20261227-100000.000/.."} {
		if _, err := f.deployer.Log(f.id, id, 0); err == nil {
			t.Errorf("log of %q gave no error", id)
		}
		if _, err := f.deployer.Instructions(f.id, id); err == nil {
			t.Errorf("instructions of %q gave no error", id)
		}
	}
}
