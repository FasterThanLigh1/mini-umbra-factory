// Package proc runs child processes so that nothing they start outlives them.
package proc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

var (
	ErrStopped  = errors.New("stopped")
	ErrTimedOut = errors.New("timed out")
)

const (
	defaultGrace = 5 * time.Second
	killWait     = 2 * time.Second
	drainWait    = time.Second
	pollInterval = 20 * time.Millisecond
)

// Command describes one child process.
type Command struct {
	Path string
	Args []string
	Dir  string
	// Env is added to the environment of the app.
	Env   []string
	Stdin string
	// Stdout and Stderr are each written to by one goroutine. Without Stderr, both go to Stdout in order.
	Stdout io.Writer
	Stderr io.Writer
	// Timeout is unlimited when zero.
	Timeout time.Duration
	// Grace is how long processes may take to end by themselves, 5 seconds when zero.
	Grace time.Duration
	// LeaveDetached spares processes that moved to a session of their own,
	// such as an ssh-agent that the user's shell profile starts.
	LeaveDetached bool
}

// Run waits until the process and everything it started have ended.
// It returns the exit code when the process ended by itself, which is -1 after a signal.
// Otherwise the error is ErrStopped (ctx was cancelled), ErrTimedOut, or the reason it did not start.
func Run(ctx context.Context, c Command) (int, error) {
	if ctx.Err() != nil {
		return -1, ErrStopped
	}
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Dir = c.Dir
	// A new session is also a new process group. Without a terminal, a password prompt fails instead of hanging.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	family := newFamily(c.LeaveDetached)
	cmd.Env = append(os.Environ(), c.Env...)
	if family.marker != "" {
		cmd.Env = append(cmd.Env, family.marker)
	}

	pipes, err := connect(cmd, c)
	if err != nil {
		return -1, err
	}
	if err := cmd.Start(); err != nil {
		pipes.abandon()
		return -1, fmt.Errorf("start %s: %w", c.Path, err)
	}
	pipes.start()
	family.groups[cmd.Process.Pid] = true

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	var timeout <-chan time.Time
	if c.Timeout > 0 {
		timer := time.NewTimer(c.Timeout)
		defer timer.Stop()
		timeout = timer.C
	}
	var waitErr, reason error
	ended := false
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for !ended && reason == nil {
		select {
		case waitErr = <-exited:
			ended = true
		case <-ctx.Done():
			reason = ErrStopped
		case <-timeout:
			reason = ErrTimedOut
		case <-ticker.C:
			if _, err := family.scan(); err != nil {
				reason = fmt.Errorf("follow the processes of %s: %w", c.Path, err)
			}
		}
	}

	grace := c.Grace
	if grace == 0 {
		grace = defaultGrace
	}
	endErr := family.end(grace)
	if !ended && endErr != nil {
		// Without this, a failure to end the family would make the wait below endless.
		_ = cmd.Process.Kill()
	}
	if !ended {
		waitErr = <-exited
	}
	outputErr := pipes.finish()

	if reason != nil {
		return -1, errors.Join(reason, endErr)
	}
	if endErr != nil {
		return -1, endErr
	}
	var exit *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exit) {
		return -1, waitErr
	}
	return cmd.ProcessState.ExitCode(), outputErr
}

// pipes are managed here and not by exec.Cmd, whose Wait would block for as long as
// a left-over child holds the output open, before that child can be stopped.
type pipes struct {
	childEnds []*os.File
	ourEnds   []*os.File
	copies    []func() error
	results   chan error
}

func connect(cmd *exec.Cmd, c Command) (*pipes, error) {
	p := &pipes{}
	if c.Stdin != "" {
		r, w, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		p.childEnds, p.ourEnds = append(p.childEnds, r), append(p.ourEnds, w)
		cmd.Stdin = r
		p.copies = append(p.copies, func() error {
			// A process may exit without reading its input, which is not an error of the run.
			_, _ = io.WriteString(w, c.Stdin)
			return w.Close()
		})
	}
	for _, out := range []struct {
		dst  io.Writer
		file *io.Writer
	}{{c.Stdout, &cmd.Stdout}, {c.Stderr, &cmd.Stderr}} {
		if out.dst == nil {
			continue
		}
		r, w, err := os.Pipe()
		if err != nil {
			p.abandon()
			return nil, err
		}
		p.childEnds, p.ourEnds = append(p.childEnds, w), append(p.ourEnds, r)
		*out.file = w
		p.copies = append(p.copies, func() error {
			_, err := io.Copy(out.dst, r)
			if err != nil {
				// Keep reading, or the process would block on a full pipe.
				_, _ = io.Copy(io.Discard, r)
			}
			return err
		})
	}
	if c.Stderr == nil {
		cmd.Stderr = cmd.Stdout
	}
	return p, nil
}

func (p *pipes) start() {
	closeAll(p.childEnds)
	p.results = make(chan error, len(p.copies))
	for _, copy := range p.copies {
		go func() { p.results <- copy() }()
	}
}

// finish waits for the remaining output. A process that left the group can hold a pipe open forever,
// so reading ends after a short while.
func (p *pipes) finish() error {
	timer := time.AfterFunc(drainWait, func() { closeAll(p.ourEnds) })
	defer timer.Stop()
	var errs []error
	for range p.copies {
		if err := <-p.results; err != nil && !errors.Is(err, os.ErrClosed) {
			errs = append(errs, err)
		}
	}
	closeAll(p.ourEnds)
	return errors.Join(errs...)
}

func (p *pipes) abandon() {
	closeAll(p.childEnds)
	closeAll(p.ourEnds)
}

// closeAll ignores errors: a pipe end can already be closed, and nothing is lost by closing it.
func closeAll(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}
