package build

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/check"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/goals"
)

type State string

const (
	Running State = factory.StateRunning
	Passed  State = "passed"
	Failed  State = "failed"
	Stopped State = "stopped"
	// Interrupted means that the app ended during the build.
	Interrupted State = factory.StateInterrupted
)

// Phase is what a running build does now.
type Phase string

const (
	Working  Phase = "agent"
	Checking Phase = "checks"
)

// AgentEnd is how the agent run of an attempt ended. It is empty while the agent runs.
type AgentEnd string

const (
	AgentDone     AgentEnd = "done"
	AgentTimedOut AgentEnd = "timed out"
	AgentStopped  AgentEnd = "stopped"
	AgentFailed   AgentEnd = "failed"
)

// Record is everything that is kept about a build, next to its log and the output of its checks.
type Record struct {
	ID    string `json:"id"`
	State State  `json:"state"`
	// Reason explains the state when there is more to say.
	Reason string `json:"reason"`
	Phase  Phase  `json:"phase"`
	// Checking is the goal whose check runs now.
	Checking string     `json:"checking"`
	Started  time.Time  `json:"started"`
	Ended    *time.Time `json:"ended"`
	CLI      agent.CLI  `json:"cli"`
	Branch   string     `json:"branch"`
	// Base is the branch that the build started from, or empty when a commit was checked out directly.
	Base       string `json:"base"`
	BaseCommit string `json:"baseCommit"`
	// Commit is the end of the branch.
	Commit string `json:"commit"`
	// Contract is the hash of the approved spec and goals that the build worked towards.
	Contract    string       `json:"contract"`
	MaxAttempts int          `json:"maxAttempts"`
	Goals       []goals.Goal `json:"goals"`
	// Baseline are the checks before the first attempt.
	Baseline []check.Result `json:"baseline"`
	Attempts []Attempt      `json:"attempts"`
}

type Attempt struct {
	Number  int        `json:"number"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended"`
	Agent   AgentEnd   `json:"agent"`
	// Summary is the last thing the agent said. It never decides whether a goal passes.
	Summary string         `json:"summary"`
	CostUSD float64        `json:"costUsd"`
	Checks  []check.Result `json:"checks"`
	// Commit is empty when the attempt changed nothing.
	Commit string `json:"commit"`
}

// LogEntry is one line of the log.
type LogEntry struct {
	Time    time.Time `json:"time"`
	Attempt int       `json:"attempt"`
	agent.Event
}

const (
	recordFile = "build.json"
	logFile    = "log.jsonl"
)

func checkFile(attempt int, goal string) string {
	return fmt.Sprintf("checks/%d-%s.txt", attempt, goal)
}

func folder(id string) string {
	return filepath.Join("projects", id, "builds")
}

func (b *Build) file(name string) string {
	return filepath.Join(folder(b.project.ID), b.record.ID, name)
}

func (b *Build) save() error {
	return b.store.WriteJSON(b.file(recordFile), b.record)
}

// List returns the builds of a project, newest first.
func (b *Builder) List(id string) ([]Record, error) {
	entries, err := os.ReadDir(b.store.Path(folder(id)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	records := []Record{}
	for _, entry := range slices.Backward(entries) {
		if !entry.IsDir() {
			continue
		}
		var record Record
		err := b.store.ReadJSON(filepath.Join(folder(id), entry.Name(), recordFile), &record)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			// One broken record must not hide the others.
			record = Record{ID: entry.Name(), State: Failed, Reason: "This record cannot be read: " + err.Error()}
		}
		records = append(records, record)
	}
	return records, nil
}

// path returns a file of a build. The names come from the frontend, so they may not lead anywhere else.
func path(id, build, name string) (string, error) {
	if _, err := time.Parse(idFormat, build); err != nil {
		return "", fmt.Errorf("%q is not a build", build)
	}
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("%q is not a file of a build", name)
	}
	return filepath.Join(folder(id), build, name), nil
}

// Log returns the entries of a build's log after the first skip entries.
func (b *Builder) Log(id, build string, skip int) ([]LogEntry, error) {
	name, err := path(id, build, logFile)
	if err != nil {
		return nil, err
	}
	lines, err := b.store.ReadLog(name)
	if err != nil {
		return nil, err
	}
	entries := []LogEntry{}
	for _, line := range lines[min(max(skip, 0), len(lines)):] {
		var entry LogEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// CheckOutput returns what a check printed. Attempt 0 are the checks before the first attempt.
func (b *Builder) CheckOutput(id, build string, attempt int, goal string) (string, error) {
	name, err := path(id, build, checkFile(attempt, goal))
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(b.store.Path(name))
	return string(data), err
}
