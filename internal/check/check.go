// Package check runs the check command of a goal and decides whether the goal is met.
package check

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"umbra-factory/internal/goals"
	"umbra-factory/internal/proc"
)

// maxOutput is how much of the end of the output is kept.
const maxOutput = 1 << 20

type Result struct {
	Goal     string `json:"goal"`
	Passed   bool   `json:"passed"`
	TimedOut bool   `json:"timedOut"`
	// ExitCode is -1 when a signal or the time limit ended the check.
	ExitCode int     `json:"exitCode"`
	Seconds  float64 `json:"seconds"`
}

// Run returns the result and the end of the output, with stdout and stderr in order. An error means that
// there is no result, and is proc.ErrStopped when ctx was cancelled.
func Run(ctx context.Context, dir string, goal goals.Goal) (Result, string, error) {
	output := &tail{}
	started := time.Now()
	code, err := proc.Run(ctx, proc.Command{
		Path:    "/bin/sh",
		Args:    []string{"-c", goal.Check},
		Dir:     dir,
		Stdout:  output,
		Timeout: goal.Timeout(),
	})
	timedOut := errors.Is(err, proc.ErrTimedOut)
	if err != nil && !timedOut {
		return Result{}, output.String(), err
	}
	return Result{
		Goal:     goal.ID,
		Passed:   !timedOut && code == 0,
		TimedOut: timedOut,
		ExitCode: code,
		Seconds:  math.Round(time.Since(started).Seconds()*10) / 10,
	}, output.String(), nil
}

// tail keeps the end of what is written to it.
type tail struct{ data []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	// Cutting only now and then keeps long outputs cheap.
	if len(t.data) > 2*maxOutput {
		t.data = append(t.data[:0], t.data[len(t.data)-maxOutput:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	data := t.data
	if len(data) > maxOutput {
		data = data[len(data)-maxOutput:]
	}
	return strings.ToValidUTF8(string(data), "\uFFFD")
}
