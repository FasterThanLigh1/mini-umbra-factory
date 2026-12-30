// Package factory runs at most one operation per project and reports what happens.
package factory

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"umbra-factory/internal/agent"
)

var (
	// ErrBusy is returned when a project already has an active operation.
	ErrBusy = errors.New("this project is busy. Wait until the current operation ends, or stop it")
	// ErrQuitting is returned when the app is about to quit.
	ErrQuitting = errors.New("the app is quitting")
)

type Kind string

const (
	// Chat is a reply in the spec chat.
	Chat Kind = "chat"
	// Question is a reply in the general chat.
	Question Kind = "question"
	Build    Kind = "build"
	Deploy   Kind = "deploy"
	// Publish sends the work of a passed build to the remote repository.
	Publish Kind = "push"
)

type Operation struct {
	Project string    `json:"project"`
	Kind    Kind      `json:"kind"`
	Started time.Time `json:"started"`
}

type EventType string

const (
	Started EventType = "started"
	Output  EventType = "output"
	// Changed tells that the stored record of the operation is newer than what a view shows.
	Changed  EventType = "changed"
	Finished EventType = "finished"
)

type Event struct {
	// Seq grows by one per event, so a view can combine a snapshot with the events after it.
	Seq     uint64    `json:"seq"`
	Project string    `json:"project"`
	Kind    Kind      `json:"kind"`
	Type    EventType `json:"type"`
	// Output is set for Output only.
	Output *agent.Event `json:"output,omitempty"`
	// Error is set when an operation finished with an error.
	Error string `json:"error,omitempty"`
}

// Snapshot is the state after the event with number Seq.
type Snapshot struct {
	Seq    uint64      `json:"seq"`
	Active []Operation `json:"active"`
}

// Report is how an operation tells what happens. Its functions are safe for concurrent use.
type Report struct {
	Output  func(agent.Event)
	Changed func()
}

// Work is one operation. It returns after ctx is cancelled and its processes have ended.
type Work func(ctx context.Context, report Report) error

type running struct {
	Operation
	stop context.CancelFunc
}

// Factory is safe for concurrent use.
type Factory struct {
	onEvent   func(Event)
	keepAwake func() (release func(), err error)

	mu       sync.Mutex
	seq      uint64
	active   map[string]*running
	quitting bool
	work     sync.WaitGroup
}

// New returns a factory. onEvent gets the events one at a time and in order. It must return quickly
// and must not call the factory. keepAwake is called for every operation and released when it ends.
func New(onEvent func(Event), keepAwake func() (release func(), err error)) *Factory {
	return &Factory{onEvent: onEvent, keepAwake: keepAwake, active: map[string]*running{}}
}

// Start runs work in the background, or refuses when the project is busy.
func (f *Factory) Start(project string, kind Kind, work Work) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.quitting {
		return ErrQuitting
	}
	if f.active[project] != nil {
		return ErrBusy
	}
	ctx, stop := context.WithCancel(context.Background())
	f.active[project] = &running{Operation{Project: project, Kind: kind, Started: time.Now()}, stop}
	f.emit(Event{Project: project, Kind: kind, Type: Started})

	f.work.Go(func() {
		defer stop()
		send := func(eventType EventType, output *agent.Event) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.emit(Event{Project: project, Kind: kind, Type: eventType, Output: output})
		}
		release, err := f.keepAwake()
		if err != nil {
			// The work can still succeed, as long as somebody uses the Mac.
			log.Print("the Mac may go to sleep during this operation: ", err)
			release = func() {}
		}
		err = work(ctx, Report{
			Output:  func(output agent.Event) { send(Output, &output) },
			Changed: func() { send(Changed, nil) },
		})
		release()
		finished := Event{Project: project, Kind: kind, Type: Finished}
		if err != nil {
			finished.Error = err.Error()
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.active, project)
		f.emit(finished)
	})
	return nil
}

func (f *Factory) emit(event Event) {
	f.seq++
	event.Seq = f.seq
	f.onEvent(event)
}

// Stop asks the operation of a project to end. The Finished event tells when it has.
func (f *Factory) Stop(project string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if operation := f.active[project]; operation != nil {
		operation.stop()
	}
}

// StopAll refuses new operations, stops the active ones and waits until they have ended.
func (f *Factory) StopAll() {
	f.mu.Lock()
	f.quitting = true
	for _, operation := range f.active {
		operation.stop()
	}
	f.mu.Unlock()
	f.work.Wait()
}

func (f *Factory) IsActive(project string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active[project] != nil
}

func (f *Factory) Snapshot() Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	active := []Operation{}
	for _, operation := range f.active {
		active = append(active, operation.Operation)
	}
	slices.SortFunc(active, func(a, b Operation) int { return strings.Compare(a.Project, b.Project) })
	return Snapshot{Seq: f.seq, Active: active}
}
