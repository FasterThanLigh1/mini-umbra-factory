package spec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

type fixture struct {
	t         *testing.T
	store     *store.Store
	projects  *project.Manager
	chats     *Chats
	id, dir   string
	cli       agent.CLI
	chooseErr error
	// agent answers a message. It says "ok" in session "s1" by default.
	agent    agent.Fake
	requests []agent.Request
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	s := store.New(t.TempDir())
	projects := project.NewManager(s, func(string) bool { return false })
	p, err := projects.Create(t.Context(), t.TempDir(), "robot")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, store: s, projects: projects, id: p.ID, dir: p.Path, cli: agent.Claude}
	f.agent = func(_ context.Context, _ agent.Request, onEvent func(agent.Event)) (agent.Result, error) {
		onEvent(agent.Event{Kind: agent.Text, Text: "ok"})
		return agent.Result{Session: "s1", Text: "ok"}, nil
	}
	f.restart()
	return f
}

// restart makes new objects on the same files, like a new start of the app.
func (f *fixture) restart() {
	f.chats = NewChats(f.store, f.projects, func(context.Context, string) (settings.Choice, error) {
		return settings.Choice{CLI: f.cli, Limits: settings.Project{TimeoutMinutes: 3}}, f.chooseErr
	}, func(agent.CLI, agent.Config) agent.Runner {
		return agent.Fake(func(ctx context.Context, req agent.Request, onEvent func(agent.Event)) (agent.Result, error) {
			f.requests = append(f.requests, req)
			return f.agent(ctx, req, onEvent)
		})
	})
}

// send returns the request that the agent got.
func (f *fixture) send(message string) agent.Request {
	f.t.Helper()
	turn, err := f.chats.Begin(f.t.Context(), f.id, message)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := turn.Run(f.t.Context(), factory.Report{Output: func(agent.Event) {}, Changed: func() {}}); err != nil {
		f.t.Fatal(err)
	}
	return f.requests[len(f.requests)-1]
}

func (f *fixture) transcript() []Entry {
	f.t.Helper()
	entries, err := f.chats.Transcript(f.id, 0)
	if err != nil {
		f.t.Fatal(err)
	}
	return entries
}

func (f *fixture) assertKinds(want ...Kind) {
	f.t.Helper()
	var got []Kind
	for _, entry := range f.transcript() {
		got = append(got, entry.Kind)
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("the transcript has %q, want %q", got, want)
	}
}

func (f *fixture) write(name, text string) {
	f.t.Helper()
	path := filepath.Join(f.dir, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) git(args ...string) {
	f.t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", f.dir}, args...)...).CombinedOutput(); err != nil {
		f.t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// assertNew checks that the agent got everything it needs to start without earlier context.
func (f *fixture) assertNew(req agent.Request, message string) {
	f.t.Helper()
	if req.Session != "" {
		f.t.Errorf("continued session %q", req.Session)
	}
	for _, part := range []string{"my own plan", goals.Format, message} {
		if !strings.Contains(req.Prompt, part) {
			f.t.Errorf("the prompt lacks %q", part)
		}
	}
}

func TestConversation(t *testing.T) {
	f := newFixture(t)
	f.write(".factory/plan.md", "my own plan")
	f.git("remote", "add", "origin", "https://example.com/robot.git")

	first := f.send("  a robot game\n")
	f.assertNew(first, "a robot game")
	if first.Folder != f.dir || first.EditOnly != ".factory" || first.Timeout.Minutes() != 3 {
		t.Errorf("got %+v", first)
	}
	if !slices.ContainsFunc(first.Env, func(v string) bool { return strings.Contains(v, "remote.origin.pushurl") }) {
		t.Errorf("pushes are not blocked: %q", first.Env)
	}
	if next := f.send("make it blue"); next.Session != "s1" || next.Prompt != "make it blue" {
		t.Errorf("follow-up: got session %q, prompt %q", next.Session, next.Prompt)
	}

	f.restart()
	f.assertKinds(User, "text", User, "text")
	if got := f.transcript()[0]; got.Text != "a robot game" || got.Time.IsZero() {
		t.Errorf("got %+v", got)
	}
	if next := f.send("and round"); next.Session != "s1" {
		t.Errorf("after a restart: got session %q", next.Session)
	}
	if rest, err := f.chats.Transcript(f.id, 4); err != nil || len(rest) != 2 || rest[0].Text != "and round" {
		t.Errorf("after four entries: got %+v, %v", rest, err)
	}
}

func TestStartOver(t *testing.T) {
	f := newFixture(t)
	f.write(".factory/plan.md", "my own plan")
	if err := f.chats.StartOver(f.id); err != nil {
		t.Fatal(err)
	}
	f.assertKinds()

	f.send("a robot game")
	f.write(".factory/spec.md", "the spec")
	for range 2 {
		if err := f.chats.StartOver(f.id); err != nil {
			t.Fatal(err)
		}
	}
	f.assertNew(f.send("a chess game"), "a chess game")
	f.assertKinds(User, "text", New, User, "text")
	if file, err := f.projects.ReadFile(f.id, project.SpecFile); err != nil || file.Text != "the spec" {
		t.Errorf("spec.md: got %+v, %v", file, err)
	}
}

func TestOtherCLI(t *testing.T) {
	f := newFixture(t)
	f.write(".factory/plan.md", "my own plan")
	f.send("a robot game")
	f.cli = agent.OpenCode
	f.assertNew(f.send("make it blue"), "make it blue")
	f.assertKinds(User, "text", New, User, "text")
	if got := f.transcript()[2].Text; !strings.Contains(got, "OpenCode") {
		t.Errorf("the user is told %q", got)
	}
	if next := f.send("and round"); next.Session != "s1" {
		t.Errorf("got session %q", next.Session)
	}
}

func TestOtherFilesChanged(t *testing.T) {
	f := newFixture(t)
	f.write("mine.txt", "before the message")
	f.agent = func(context.Context, agent.Request, func(agent.Event)) (agent.Result, error) {
		f.write(".factory/spec.md", "the spec")
		f.write(".factory/goals.json", "{}")
		return agent.Result{Session: "s1"}, nil
	}
	f.send("a robot game")
	f.assertKinds(User)

	f.agent = func(context.Context, agent.Request, func(agent.Event)) (agent.Result, error) {
		f.write("mine.txt", "changed")
		f.write("src/main.go", "package main")
		return agent.Result{Session: "s1"}, nil
	}
	f.send("go on")
	f.assertKinds(User, User, OtherFiles)
	if got := f.transcript()[2].Files; !slices.Equal(got, []string{"mine.txt", "src/main.go"}) {
		t.Errorf("got %q", got)
	}
	if data, err := os.ReadFile(filepath.Join(f.dir, "src/main.go")); err != nil || string(data) != "package main" {
		t.Errorf("the change was reverted: %q, %v", data, err)
	}
}

func TestReplyEndsEarly(t *testing.T) {
	failure := &agent.Failure{CLI: agent.Claude, Message: "no credit"}
	for _, test := range []struct {
		name     string
		answered bool
		err      error
		kind     Kind
		text     string
		session  string
	}{
		{"stopped", true, proc.ErrStopped, Stopped, "", "s1"},
		{"timed out", true, proc.ErrTimedOut, Failed, "3 minutes", "s1"},
		{"failed", true, failure, Failed, "no credit", "s1"},
		{"failed before an answer", false, failure, Failed, "no credit", ""},
	} {
		f := newFixture(t)
		works := f.agent
		f.agent = func(_ context.Context, _ agent.Request, onEvent func(agent.Event)) (agent.Result, error) {
			if test.answered {
				onEvent(agent.Event{Kind: agent.Text, Text: "let me"})
			}
			f.write("left.txt", "half")
			return agent.Result{Session: "s1"}, test.err
		}
		f.send("a robot game")
		entries := f.transcript()
		end := entries[len(entries)-2]
		if end.Kind != test.kind || !strings.Contains(end.Text, test.text) || entries[len(entries)-1].Kind != OtherFiles {
			t.Errorf("%s: got %+v", test.name, entries)
		}
		f.agent = works
		if next := f.send("go on"); next.Session != test.session {
			t.Errorf("%s: the next message has session %q, want %q", test.name, next.Session, test.session)
		}
	}
}

// The files are compared even though the context of the reply is cancelled.
func TestStopWhileAnswering(t *testing.T) {
	f := newFixture(t)
	ctx, stop := context.WithCancel(t.Context())
	f.agent = func(ctx context.Context, _ agent.Request, onEvent func(agent.Event)) (agent.Result, error) {
		f.write("left.txt", "half")
		stop()
		<-ctx.Done()
		return agent.Result{}, proc.ErrStopped
	}
	turn, err := f.chats.Begin(ctx, f.id, "a robot game")
	if err != nil {
		t.Fatal(err)
	}
	if err := turn.Run(ctx, factory.Report{Output: func(agent.Event) {}, Changed: func() {}}); err != nil {
		t.Fatal(err)
	}
	f.assertKinds(User, Stopped, OtherFiles)
}

func TestBeginRefuses(t *testing.T) {
	f := newFixture(t)
	refused := func(name, message, want string) {
		t.Helper()
		if _, err := f.chats.Begin(t.Context(), f.id, message); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", name, err, want)
		}
	}
	refused("no text", " \n", "empty")
	f.chooseErr = errors.New("Claude Code was not found")
	refused("no CLI", "hi", "not found")
	f.chooseErr = nil
	if err := os.Rename(f.dir, f.dir+"-moved"); err != nil {
		t.Fatal(err)
	}
	refused("no folder", "hi", "missing")
	f.assertKinds()
}

func TestQuestions(t *testing.T) {
	f := newFixture(t)
	f.send("a robot game")
	facts := "one test failed"
	f.chats = NewQuestions(f.store, f.projects, f.chats.choose, f.chats.newRunner, func(id string) (string, error) {
		if id != f.id {
			t.Errorf("asked for project %q", id)
		}
		return facts, nil
	})
	f.assertKinds()

	first := f.send("how did the tests go?")
	if first.Session != "" || !first.ReadOnly || first.EditOnly != "" {
		t.Errorf("got %+v", first)
	}
	for _, part := range []string{facts, "how did the tests go?", "Do not change"} {
		if !strings.Contains(first.Prompt, part) {
			t.Errorf("the prompt lacks %q", part)
		}
	}
	if next := f.send("why?"); next.Session != "s1" || next.Prompt != "why?" {
		t.Errorf("follow-up: got session %q, prompt %q", next.Session, next.Prompt)
	}
	facts = "all tests pass"
	if next := f.send("and now?"); next.Session != "s1" || !strings.Contains(next.Prompt, facts) || !strings.Contains(next.Prompt, "and now?") {
		t.Errorf("after a build: got session %q, prompt %q", next.Session, next.Prompt)
	}
	if next := f.send("sure?"); next.Prompt != "sure?" {
		t.Errorf("got prompt %q", next.Prompt)
	}

	f.agent = func(context.Context, agent.Request, func(agent.Event)) (agent.Result, error) {
		f.write("main.go", "package main")
		return agent.Result{Session: "s1"}, nil
	}
	f.send("look again")
	entries := f.transcript()
	if last := entries[len(entries)-1]; last.Kind != OtherFiles || !slices.Equal(last.Files, []string{"main.go"}) {
		t.Errorf("got %+v", last)
	}
}
