// Package spec holds the conversation that turns an idea into spec.md and goals.json.
package spec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/git"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/proc"
	"umbra-factory/internal/project"
	"umbra-factory/internal/settings"
	"umbra-factory/internal/store"
)

// compareWait limits the Git commands that look for changed files, also after a stop.
const compareWait = 30 * time.Second

type Kind string

// The transcript also has every kind of agent.Event.
const (
	User Kind = "user"
	// New starts a conversation in which the agent does not know the entries above.
	New Kind = "new"
	// OtherFiles lists files outside the step folder that changed during a reply.
	OtherFiles Kind = "files"
	Stopped    Kind = "stopped"
	// Failed is the reason why a reply ended early.
	Failed Kind = "failed"
)

// Entry is one line of the transcript.
type Entry struct {
	Time  time.Time `json:"time"`
	Kind  Kind      `json:"kind"`
	Tool  string    `json:"tool,omitempty"`
	Text  string    `json:"text"`
	Files []string  `json:"files,omitempty"`
}

// state is what the next message needs to continue the conversation.
type state struct {
	CLI agent.CLI `json:"cli"`
	// Session is empty when the next message starts a conversation.
	Session string `json:"session"`
}

func stateFile(id string) string      { return filepath.Join("projects", id, "chat.json") }
func transcriptFile(id string) string { return filepath.Join("projects", id, "chat.jsonl") }

// Chats has one conversation per project. The caller makes sure that a project has one operation at a time.
type Chats struct {
	store     *store.Store
	projects  *project.Manager
	choose    func(ctx context.Context, id string) (settings.Choice, error)
	newRunner func(agent.CLI, agent.Config) agent.Runner
}

// NewChats takes the function that chooses the CLI of a project and the one that makes a runner for it.
func NewChats(
	s *store.Store,
	projects *project.Manager,
	choose func(ctx context.Context, id string) (settings.Choice, error),
	newRunner func(agent.CLI, agent.Config) agent.Runner,
) *Chats {
	return &Chats{store: s, projects: projects, choose: choose, newRunner: newRunner}
}

// Transcript returns the entries after the first skip entries, including those of earlier conversations.
func (c *Chats) Transcript(id string, skip int) ([]Entry, error) {
	lines, err := c.store.ReadLog(transcriptFile(id))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	entries := []Entry{}
	for _, line := range lines[min(max(skip, 0), len(lines)):] {
		var entry Entry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// StartOver makes the next message start a new conversation. The files of the project stay as they are.
func (c *Chats) StartOver(id string) error {
	if err := c.store.WriteJSON(stateFile(id), state{}); err != nil {
		return err
	}
	return c.divide(id, "The agent does not know the messages above.")
}

// divide marks the start of a new conversation, unless nothing was said since the last one.
func (c *Chats) divide(id, text string) error {
	entries, err := c.Transcript(id, 0)
	if err != nil || len(entries) == 0 || entries[len(entries)-1].Kind == New {
		return err
	}
	return c.add(id, Entry{Kind: New, Text: text})
}

func (c *Chats) add(id string, entries ...Entry) error {
	log, err := c.store.OpenLog(transcriptFile(id))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		entry.Time = time.Now()
		err = errors.Join(err, log.Append(entry))
	}
	return errors.Join(err, log.Close())
}

// Turn is one message to the agent, ready to be sent.
type Turn struct {
	*Chats
	project project.Project
	state   state
	runner  agent.Runner
	request agent.Request
	before  git.Snapshot
}

// Begin checks that the message can be sent and adds it to the transcript. An error is a reason for the user.
func (c *Chats) Begin(ctx context.Context, id, message string) (*Turn, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return nil, errors.New("the message is empty")
	}
	p, err := c.projects.Get(id)
	if err != nil {
		return nil, err
	}
	// This also fails when the project folder is missing.
	plan, err := c.projects.ReadFile(id, project.PlanFile)
	if err != nil {
		return nil, err
	}
	choice, err := c.choose(ctx, id)
	if err != nil {
		return nil, err
	}
	env, err := git.PushBlock(ctx, p.Path)
	if err != nil {
		return nil, err
	}
	before, err := git.TakeSnapshot(ctx, p.Path)
	if err != nil {
		return nil, err
	}

	var last state
	if err := c.store.ReadJSON(stateFile(id), &last); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	divider := "The agent does not know the messages above."
	if last.Session != "" && last.CLI != choice.CLI {
		divider = fmt.Sprintf("This project now uses %s, which does not know the messages above.", choice.CLI.Title())
		last.Session = ""
	}
	prompt := message
	if last.Session == "" {
		prompt = firstPrompt(plan.Text, message)
		if err := c.divide(id, divider); err != nil {
			return nil, err
		}
	}
	if err := c.add(id, Entry{Kind: User, Text: message}); err != nil {
		return nil, err
	}
	return &Turn{
		Chats:   c,
		project: p,
		state:   state{CLI: choice.CLI, Session: last.Session},
		runner:  c.newRunner(choice.CLI, choice.Config),
		before:  before,
		request: agent.Request{
			Folder:   p.Path,
			Prompt:   prompt,
			Env:      env,
			Session:  last.Session,
			EditOnly: project.Folder,
			Timeout:  time.Duration(choice.Limits.TimeoutMinutes) * time.Minute,
		},
	}, nil
}

func firstPrompt(plan, message string) string {
	return fmt.Sprintf("%s\n\n# Format of goals.json\n\n%s\n\n"+
		"You can read the project, but only change files in `%s/`, with your file tools: shell commands that write are refused. Your answer is shown in a chat, where I reply.\n\n"+
		"# My message\n\n%s", strings.TrimSpace(plan), goals.Format, project.Folder, message)
}

// Run sends the message and waits for the reply. What the agent does wrong is in the transcript. The
// error is only set when the factory itself failed.
func (t *Turn) Run(ctx context.Context, report factory.Report) error {
	report.Changed()
	log, err := t.store.OpenLog(transcriptFile(t.project.ID))
	if err != nil {
		return err
	}
	var logErr error
	add := func(entry Entry) {
		entry.Time = time.Now()
		logErr = errors.Join(logErr, log.Append(entry))
	}
	answered := false
	result, runErr := t.runner.Run(ctx, t.request, func(event agent.Event) {
		answered = answered || event.Kind == agent.Text || event.Kind == agent.Tool
		add(Entry{Kind: Kind(event.Kind), Tool: event.Tool, Text: event.Text})
		report.Output(event)
	})

	// Without an answer it is not certain that the session has the message, so a new one is safer.
	var stateErr error
	if result.Session != "" && (runErr == nil || answered) {
		t.state.Session = result.Session
		stateErr = t.store.WriteJSON(stateFile(t.project.ID), t.state)
	}
	switch {
	case errors.Is(runErr, proc.ErrStopped):
		add(Entry{Kind: Stopped})
	case errors.Is(runErr, proc.ErrTimedOut):
		add(Entry{Kind: Failed, Text: fmt.Sprintf("The reply took longer than the limit of %d minutes.", int(t.request.Timeout.Minutes()))})
	case runErr != nil:
		add(Entry{Kind: Failed, Text: runErr.Error()})
	}
	files, compareErr := t.otherFiles(ctx)
	if len(files) > 0 {
		add(Entry{Kind: OtherFiles, Files: files})
	}
	err = errors.Join(logErr, log.Close(), stateErr, compareErr)
	report.Changed()
	return err
}

// otherFiles lists what changed outside the step folder since the message was sent.
func (t *Turn) otherFiles(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), compareWait)
	defer cancel()
	after, err := git.TakeSnapshot(ctx, t.project.Path)
	if err != nil {
		return nil, err
	}
	paths, err := after.ChangedSince(ctx, t.project.Path, t.before)
	return slices.DeleteFunc(paths, func(path string) bool {
		return strings.HasPrefix(path, project.Folder+"/")
	}), err
}
