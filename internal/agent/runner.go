package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"umbra-factory/internal/proc"
)

// Runner runs an agent once. The error is proc.ErrStopped, proc.ErrTimedOut or a *Failure when the
// run started but did not succeed. The result is valid in every case, as far as the run got.
type Runner interface {
	Run(ctx context.Context, req Request, onEvent func(Event)) (Result, error)
}

type Request struct {
	Folder string
	Prompt string
	// Env is added to the environment of the CLI and of everything it runs.
	Env []string
	// Session continues an earlier conversation. A new one starts when it is empty.
	Session string
	// EditOnly is the only folder of the project that the file tools may change. Commands follow the
	// permission level and can still write elsewhere. Claude Code cannot combine this with a permission
	// level, so there only the prompt asks for it.
	EditOnly string
	// ReadOnly takes the file tools that write away, with the same limit for commands.
	ReadOnly bool
	// Timeout is unlimited when zero.
	Timeout time.Duration
}

func (r Request) limited() bool { return r.EditOnly != "" || r.ReadOnly }

type EventKind string

const (
	// Text is something the agent said.
	Text EventKind = "text"
	// Tool is an action that the agent takes.
	Tool EventKind = "tool"
	// Denied is an action that the permission rules did not allow.
	Denied EventKind = "denied"
	// Problem is an error or a retry reported by the CLI.
	Problem EventKind = "problem"
	// Raw is a line that was not recognized, or that the CLI wrote to stderr.
	Raw EventKind = "raw"
)

type Event struct {
	Kind EventKind `json:"kind"`
	// Tool is the name of the tool for Tool and Denied.
	Tool string `json:"tool,omitempty"`
	Text string `json:"text"`
}

type Result struct {
	Session string `json:"session"`
	// Text is the last thing the agent said.
	Text string `json:"text"`
	// CostUSD is what the CLI reports. Claude Code counts the whole session, OpenCode this run only.
	CostUSD float64 `json:"costUsd"`
}

// Failure is a run that the CLI ended with an error.
type Failure struct {
	CLI     CLI
	Message string
	// Login is set when the CLI is not logged in, which only the user can solve.
	Login bool
}

func (f *Failure) Error() string {
	if f.Login {
		return fmt.Sprintf("%s: %s. Log in by running %s in a terminal, then try again", f.CLI.Title(), strings.TrimRight(f.Message, "."), f.CLI)
	}
	return f.CLI.Title() + ": " + f.Message
}

// New returns a Runner for an installed CLI.
func New(cli CLI, config Config) Runner {
	return &runner{cli: cli, config: config}
}

type runner struct {
	cli    CLI
	config Config
}

// parser follows the output of one run.
type parser interface {
	// line returns the events of one line of stdout, or false when it does not recognize the line.
	line(data []byte) ([]Event, bool)
	result() Result
	// failure returns nil when the output ended with a successful result.
	failure() *Failure
}

func (r *runner) Run(ctx context.Context, req Request, onEvent func(Event)) (Result, error) {
	cmd := proc.Command{Path: r.config.Path, Dir: req.Folder, Env: req.Env, Timeout: req.Timeout}
	var p parser
	if r.cli == OpenCode {
		cmd.Args = openCodeArgs(r.config, req)
		if req.limited() {
			limits, err := openCodeLimits(req.EditOnly)
			if err != nil {
				return Result{}, err
			}
			cmd.Env = append(slices.Clone(cmd.Env), limits)
		}
		p = &openCodeParser{session: req.Session}
	} else {
		cmd.Args, cmd.Stdin = claudeArgs(r.config, req), req.Prompt
		p = &claudeParser{session: req.Session}
	}

	// Stdout and stderr are read at the same time, but onEvent gets one event at a time.
	var mu sync.Mutex
	var lastWarning string
	stdout := &lineWriter{onLine: func(line []byte) {
		mu.Lock()
		defer mu.Unlock()
		events, known := p.line(line)
		if !known {
			events = []Event{{Kind: Raw, Text: string(line)}}
		}
		for _, event := range events {
			onEvent(event)
		}
	}}
	stderr := &lineWriter{onLine: func(line []byte) {
		mu.Lock()
		defer mu.Unlock()
		lastWarning = string(colors.ReplaceAll(line, nil))
		onEvent(Event{Kind: Raw, Text: lastWarning})
	}}
	cmd.Stdout, cmd.Stderr = stdout, stderr

	code, err := proc.Run(ctx, cmd)
	stdout.flush()
	stderr.flush()
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		return p.result(), err
	}
	failure := p.failure()
	if failure == nil && code != 0 {
		failure = &Failure{}
	}
	if failure == nil {
		return p.result(), nil
	}
	failure.CLI = r.cli
	if failure.Message == "" {
		failure.Message = lastWarning
	}
	if failure.Message == "" {
		failure.Message = fmt.Sprintf("ended without a result (exit code %d)", code)
	}
	return p.result(), failure
}

// colors matches the terminal codes that a CLI can write even when stderr is not a terminal.
var colors = regexp.MustCompile("\x1b\\[[0-9;]*m")

// IsLogin reports whether the user has to log in to the CLI first.
func IsLogin(err error) bool {
	var failure *Failure
	return errors.As(err, &failure) && failure.Login
}

// lineWriter passes on whole lines without a length limit, as one line can hold a whole file.
type lineWriter struct {
	onLine func([]byte)
	rest   []byte
}

func (w *lineWriter) Write(data []byte) (int, error) {
	n := len(data)
	for {
		line, after, found := bytes.Cut(data, []byte("\n"))
		if !found {
			w.rest = append(w.rest, data...)
			return n, nil
		}
		w.emit(append(w.rest, line...))
		w.rest = w.rest[:0]
		data = after
	}
}

func (w *lineWriter) flush() {
	w.emit(w.rest)
	w.rest = nil
}

func (w *lineWriter) emit(line []byte) {
	if line = bytes.TrimSpace(line); len(line) > 0 {
		w.onLine(line)
	}
}
