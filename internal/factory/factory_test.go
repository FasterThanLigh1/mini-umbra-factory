package factory

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/store"
)

// recorder keeps events. The factory calls it one event at a time, which -race verifies.
type recorder struct {
	events   []Event
	finished chan Event
}

func newRecorder() *recorder {
	return &recorder{finished: make(chan Event, 1000)}
}

func (r *recorder) add(event Event) {
	r.events = append(r.events, event)
	if event.Type == Finished {
		r.finished <- event
	}
}

func (r *recorder) waitFinished(t *testing.T) Event {
	t.Helper()
	select {
	case event := <-r.finished:
		return event
	case <-time.After(5 * time.Second):
		t.Fatal("the operation did not finish")
		return Event{}
	}
}

func noHold() (func(), error) { return func() {}, nil }

func untilStopped(ctx context.Context, _ Report) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestEventsOfOneOperation(t *testing.T) {
	r := newRecorder()
	f := New(r.add, noHold)
	err := f.Start("a", Build, func(_ context.Context, report Report) error {
		report.Output(agent.Event{Kind: agent.Text, Text: "hello"})
		return errors.New("broken")
	})
	if err != nil {
		t.Fatal(err)
	}
	r.waitFinished(t)
	f.StopAll()

	if len(r.events) != 3 {
		t.Fatalf("got %+v", r.events)
	}
	for i, want := range []EventType{Started, Output, Finished} {
		got := r.events[i]
		if got.Type != want || got.Seq != uint64(i+1) || got.Project != "a" || got.Kind != Build {
			t.Errorf("event %d: got %+v, want type %s", i, got, want)
		}
	}
	if r.events[1].Output.Text != "hello" || r.events[2].Error != "broken" {
		t.Errorf("got %+v", r.events)
	}
}

func TestOneOperationPerProject(t *testing.T) {
	r := newRecorder()
	f := New(r.add, noHold)
	defer f.StopAll()
	if err := f.Start("a", Build, untilStopped); err != nil {
		t.Fatal(err)
	}
	if err := f.Start("a", Chat, untilStopped); !errors.Is(err, ErrBusy) {
		t.Errorf("got %v, want ErrBusy", err)
	}
	f.Stop("a")
	r.waitFinished(t)
	if err := f.Start("a", Chat, untilStopped); err != nil {
		t.Errorf("after the first operation ended: %v", err)
	}
}

func TestProjectsRunInParallel(t *testing.T) {
	r := newRecorder()
	f := New(r.add, noHold)
	defer f.StopAll()
	for _, project := range []string{"b", "a"} {
		if err := f.Start(project, Build, untilStopped); err != nil {
			t.Fatal(err)
		}
	}
	if s := f.Snapshot(); s.Seq != 2 || len(s.Active) != 2 || s.Active[0].Project != "a" || s.Active[0].Kind != Build {
		t.Errorf("got %+v", s)
	}
	f.Stop("a")
	if event := r.waitFinished(t); event.Project != "a" {
		t.Errorf("%s finished, want a", event.Project)
	}
	if f.IsActive("a") || !f.IsActive("b") {
		t.Error("stopping a must end a only")
	}
	f.Stop("a")
}

func TestKeepsAwakeWhileActive(t *testing.T) {
	r := newRecorder()
	var held atomic.Int32
	f := New(r.add, func() (func(), error) {
		held.Add(1)
		return func() { held.Add(-1) }, nil
	})
	defer f.StopAll()
	during := make(chan int32, 2)
	for _, project := range []string{"a", "b"} {
		err := f.Start(project, Chat, func(ctx context.Context, report Report) error {
			during <- held.Load()
			return untilStopped(ctx, report)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if first, second := <-during, <-during; first < 1 || second < 1 {
		t.Errorf("work ran with %d and %d holds", first, second)
	}
	f.Stop("a")
	r.waitFinished(t)
	if got := held.Load(); got != 1 {
		t.Errorf("%d holds while one operation is active", got)
	}
	f.Stop("b")
	r.waitFinished(t)
	if got := held.Load(); got != 0 {
		t.Errorf("%d holds after the last operation ended", got)
	}
}

func TestRunsWhenKeepingAwakeFails(t *testing.T) {
	r := newRecorder()
	f := New(r.add, func() (func(), error) { return nil, errors.New("no caffeinate") })
	defer f.StopAll()
	if err := f.Start("a", Build, func(context.Context, Report) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if event := r.waitFinished(t); event.Error != "" {
		t.Errorf("got %q", event.Error)
	}
}

func TestStopAllWaitsAndRefuses(t *testing.T) {
	f := New(func(Event) {}, noHold)
	cleaned := false
	err := f.Start("a", Build, func(ctx context.Context, _ Report) error {
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond)
		cleaned = true
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	f.StopAll()
	if !cleaned || f.IsActive("a") {
		t.Error("StopAll returned before the operation ended")
	}
	if err := f.Start("b", Build, untilStopped); !errors.Is(err, ErrQuitting) {
		t.Errorf("got %v, want ErrQuitting", err)
	}
}

func TestConcurrentUse(t *testing.T) {
	r := newRecorder()
	f := New(r.add, noHold)
	var callers sync.WaitGroup
	for i := range 40 {
		project := string(rune('a' + i%4))
		callers.Go(func() {
			err := f.Start(project, Build, func(_ context.Context, report Report) error {
				var writers sync.WaitGroup
				for range 5 {
					writers.Go(func() { report.Output(agent.Event{Kind: agent.Text}) })
				}
				writers.Wait()
				return nil
			})
			if err != nil && !errors.Is(err, ErrBusy) {
				t.Error(err)
			}
			f.Snapshot()
			f.IsActive(project)
			f.Stop(project)
		})
	}
	callers.Wait()
	f.StopAll()

	active := map[string]bool{}
	for i, event := range r.events {
		if event.Seq != uint64(i+1) {
			t.Fatalf("event %d has number %d", i, event.Seq)
		}
		if active[event.Project] == (event.Type == Started) {
			t.Fatalf("%s while active is %v", event.Type, active[event.Project])
		}
		active[event.Project] = event.Type != Finished
	}
}

func TestRecover(t *testing.T) {
	s := store.New(t.TempDir())
	records := map[string]string{
		"projects/a/builds/1/build.json":   `{"state":"passed","commit":"abc"}`,
		"projects/a/builds/2/build.json":   `{"state":"running","attempts":[{"number":1}],"branch":"factory/x"}`,
		"projects/b/deploys/1/deploy.json": `{"state":"running"}`,
		"projects/b/builds/1/build.json":   `{broken`,
	}
	for name, text := range records {
		if err := s.WriteFile(name, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := Recover(s); err == nil || !strings.Contains(err.Error(), "projects/b/builds/1") {
		t.Errorf("got %v, want an error that names the broken record", err)
	}

	for name, want := range map[string]string{
		"projects/a/builds/1/build.json":   "passed",
		"projects/a/builds/2/build.json":   StateInterrupted,
		"projects/b/deploys/1/deploy.json": StateInterrupted,
	} {
		var got struct {
			State    string            `json:"state"`
			Branch   string            `json:"branch"`
			Attempts []json.RawMessage `json:"attempts"`
		}
		if err := s.ReadJSON(name, &got); err != nil {
			t.Fatal(err)
		}
		if got.State != want {
			t.Errorf("%s: got %q, want %q", name, got.State, want)
		}
		if name == "projects/a/builds/2/build.json" && (got.Branch != "factory/x" || len(got.Attempts) != 1) {
			t.Errorf("other fields were lost: %+v", got)
		}
	}
	if data, err := os.ReadFile(s.Path("projects/b/builds/1/build.json")); err != nil || string(data) != "{broken" {
		t.Errorf("the broken record was changed: %q %v", data, err)
	}
	if err := Recover(store.New(t.TempDir())); err != nil {
		t.Errorf("without any records: %v", err)
	}
}
