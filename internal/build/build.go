// Package build repeats agent attempts on a separate branch until the app's own checks prove every goal.
package build

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/check"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/git"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/proc"
	"umbra-factory/internal/project"
	"umbra-factory/internal/settings"
	"umbra-factory/internal/store"
)

const (
	branchPrefix = "factory/"
	idFormat     = "20060102-150405"
	// commitWait limits the Git commands that save the work after a stop.
	commitWait = 30 * time.Second
)

// Builder starts builds and reads the records of earlier ones.
type Builder struct {
	store     *store.Store
	projects  *project.Manager
	approvals *goals.Approvals
	choose    func(ctx context.Context, id string) (settings.Choice, error)
	newRunner func(agent.CLI, agent.Config) agent.Runner
}

// New takes the function that chooses the CLI of a project and the one that makes a runner for it.
func New(
	s *store.Store,
	projects *project.Manager,
	approvals *goals.Approvals,
	choose func(ctx context.Context, id string) (settings.Choice, error),
	newRunner func(agent.CLI, agent.Config) agent.Runner,
) *Builder {
	return &Builder{store: s, projects: projects, approvals: approvals, choose: choose, newRunner: newRunner}
}

// Start is the point that a new build would start from.
type Start struct {
	// Branch is empty when a commit is checked out directly.
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	// Changes are the uncommitted files, which have to be committed or removed first.
	Changes []string `json:"changes"`
	// Problem says why a build cannot start, apart from the state of the CLI.
	Problem string `json:"problem"`
}

// Preview shows where a build would start, without changing anything.
func (b *Builder) Preview(ctx context.Context, id string) (Start, error) {
	p, err := b.projects.Get(id)
	if err != nil {
		return Start{}, err
	}
	start := Start{Changes: []string{}}
	if p.Missing {
		start.Problem = "The project folder is missing"
		return start, nil
	}
	hasCommits, err := git.HasCommits(ctx, p.Path)
	if err != nil {
		return Start{}, err
	}
	if !hasCommits {
		start.Problem = "The repository has no commits yet"
		return start, nil
	}
	if start.Branch, err = git.Branch(ctx, p.Path); err != nil {
		return Start{}, err
	}
	if start.Commit, err = git.Head(ctx, p.Path); err != nil {
		return Start{}, err
	}
	changes, err := git.Changes(ctx, p.Path)
	if err != nil {
		return Start{}, err
	}
	review, err := b.approvals.Review(id)
	if err != nil {
		return Start{}, err
	}
	switch {
	case review.State == goals.Changed:
		start.Problem = "The spec or goals changed after you approved them"
	case review.State != goals.Approved:
		start.Problem = "The spec and goals are not approved"
	case len(changes) > 0:
		start.Problem = "There are uncommitted changes"
	}
	start.Changes = append(start.Changes, changes...)
	return start, nil
}

// Build is one build that is ready to run.
type Build struct {
	*Builder
	project  project.Project
	contract goals.Contract
	// instructions are read once, so that the agent cannot change them for later attempts.
	instructions string
	runner       agent.Runner
	timeout      time.Duration
	env          []string
	record       Record
	log          *store.Log
	report       factory.Report
}

// Begin checks the start conditions and creates the branch. An error is a reason for the user.
func (b *Builder) Begin(ctx context.Context, id string) (*Build, error) {
	start, err := b.Preview(ctx, id)
	if err != nil {
		return nil, err
	}
	if start.Problem != "" {
		return nil, errors.New(strings.Join(append([]string{start.Problem}, start.Changes...), "\n"))
	}
	p, err := b.projects.Get(id)
	if err != nil {
		return nil, err
	}
	contract, err := b.approvals.Load(id)
	if err != nil {
		return nil, err
	}
	instructions, err := b.projects.ReadFile(id, project.BuildFile)
	if err != nil {
		return nil, err
	}
	choice, err := b.choose(ctx, id)
	if err != nil {
		return nil, err
	}
	env, err := git.PushBlock(ctx, p.Path)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	run := &Build{
		Builder:      b,
		project:      p,
		contract:     contract,
		instructions: instructions.Text,
		runner:       b.newRunner(choice.CLI, choice.Config),
		timeout:      time.Duration(choice.Limits.TimeoutMinutes) * time.Minute,
		env:          env,
		record: Record{
			ID:          now.Format(idFormat),
			State:       Running,
			Phase:       Checking,
			Started:     now,
			CLI:         choice.CLI,
			Branch:      branchPrefix + now.Format(idFormat),
			Base:        start.Branch,
			BaseCommit:  start.Commit,
			Commit:      start.Commit,
			Contract:    contract.Hash(),
			MaxAttempts: choice.Limits.MaxAttempts,
			Goals:       contract.Goals,
			Baseline:    []check.Result{},
			Attempts:    []Attempt{},
		},
	}
	if err := git.NewBranch(ctx, p.Path, run.record.Branch); err != nil {
		return nil, err
	}
	return run, run.save()
}

// Run works until the build ends. The outcome is in the record. The error is only set when the
// factory itself failed, not when goals fail or the user stops the build.
func (b *Build) Run(ctx context.Context, report factory.Report) error {
	b.report = report
	report.Changed()
	var err error
	if b.log, err = b.store.OpenLog(b.file(logFile)); err != nil {
		return b.end(Failed, err.Error(), err)
	}
	state, reason, err := b.loop(ctx)
	return b.end(state, reason, errors.Join(err, b.log.Close()))
}

func (b *Build) end(state State, reason string, err error) error {
	ended := time.Now()
	b.record.State, b.record.Reason, b.record.Phase, b.record.Ended = state, reason, "", &ended
	if err := errors.Join(err, b.save()); err != nil {
		return err
	}
	b.report.Changed()
	return nil
}

// failure ends a build for a reason that belongs in its record, such as a login error.
type failure struct{ error }

func (b *Build) loop(ctx context.Context) (State, string, error) {
	results, err := b.checkAll(ctx, 0, func(done []check.Result) { b.record.Baseline = done })
	if err != nil {
		return outcome(errors.Join(err, b.commit(ctx, "checks before the first attempt stopped")))
	}
	if passed(results) == len(results) {
		// Checks can leave files behind, and a deploy needs a clean tree.
		if err := b.commit(ctx, "files from the checks"); err != nil {
			return outcome(err)
		}
		return Passed, "Every goal already passed, so the agent did not run", nil
	}
	for number := 1; number <= b.record.MaxAttempts; number++ {
		if results, err = b.attempt(ctx, number, results); err != nil {
			return outcome(err)
		}
		if passed(results) == len(results) {
			return Passed, "", nil
		}
	}
	return Failed, fmt.Sprintf("%d of %d goals still fail after the last attempt", len(results)-passed(results), len(results)), nil
}

func outcome(err error) (State, string, error) {
	var known failure
	switch {
	case errors.As(err, &known):
		return Failed, known.Error(), nil
	case errors.Is(err, proc.ErrStopped):
		return Stopped, "", nil
	}
	return Failed, err.Error(), err
}

// attempt is one agent run, then all checks, then a commit.
func (b *Build) attempt(ctx context.Context, number int, before []check.Result) ([]check.Result, error) {
	prompt, err := b.prompt(number, before)
	if err != nil {
		return nil, err
	}
	b.record.Attempts = append(b.record.Attempts, Attempt{Number: number, Started: time.Now(), Checks: []check.Result{}})
	current := &b.record.Attempts[len(b.record.Attempts)-1]
	b.record.Phase = Working
	if err := b.changed(); err != nil {
		return nil, err
	}

	var logErr error
	result, runErr := b.runner.Run(ctx, agent.Request{
		Folder:  b.project.Path,
		Prompt:  prompt,
		Env:     b.env,
		Timeout: b.timeout,
	}, func(event agent.Event) {
		logErr = errors.Join(logErr, b.log.Append(LogEntry{Time: time.Now(), Attempt: number, Event: event}))
		b.report.Output(event)
	})
	current.CostUSD, current.Summary = result.CostUSD, result.Text
	timedOut := errors.Is(runErr, proc.ErrTimedOut)
	switch {
	case runErr == nil:
		current.Agent = AgentDone
	case timedOut:
		current.Agent = AgentTimedOut
	case errors.Is(runErr, proc.ErrStopped):
		current.Agent = AgentStopped
	default:
		current.Agent, runErr = AgentFailed, failure{runErr}
	}
	if err := b.onBranch(ctx); err != nil {
		return nil, b.endAttempt(current, err)
	}
	if runErr != nil && !timedOut {
		saveErr := b.commit(ctx, fmt.Sprintf("attempt %d, agent %s", number, current.Agent))
		return nil, b.endAttempt(current, errors.Join(runErr, saveErr))
	}

	label := fmt.Sprintf("attempt %d, ", number)
	if timedOut {
		label += "agent timed out, "
	}
	results, checkErr := b.checkAll(ctx, number, func(done []check.Result) { current.Checks = done })
	if checkErr != nil {
		label += "checks stopped"
	} else {
		label += fmt.Sprintf("%d of %d goals pass", passed(results), len(results))
	}
	saveErr := b.commit(ctx, label)
	return results, b.endAttempt(current, errors.Join(checkErr, saveErr, logErr))
}

func (b *Build) endAttempt(current *Attempt, err error) error {
	ended := time.Now()
	current.Ended = &ended
	return errors.Join(err, b.changed())
}

// checkAll runs the approved checks one after another. update gets the results so far.
func (b *Build) checkAll(ctx context.Context, attempt int, update func([]check.Result)) ([]check.Result, error) {
	b.record.Phase = Checking
	if err := b.approvals.Verify(b.project.ID, b.contract); err != nil {
		if errors.Is(err, goals.ErrTampered) {
			err = failure{err}
		}
		return nil, err
	}
	results := []check.Result{}
	for _, goal := range b.contract.Goals {
		b.record.Checking = goal.ID
		if err := b.changed(); err != nil {
			return nil, err
		}
		result, output, err := check.Run(ctx, b.project.Path, goal)
		if err == nil {
			err = b.store.WriteFile(b.file(checkFile(attempt, goal.ID)), []byte(output))
		}
		if err != nil {
			b.record.Checking = ""
			return nil, err
		}
		results = append(results, result)
		update(results)
	}
	b.record.Checking = ""
	return results, b.changed()
}

func passed(results []check.Result) int {
	n := 0
	for _, result := range results {
		if result.Passed {
			n++
		}
	}
	return n
}

// saving returns a context that outlives a stop, because the unfinished work is committed after it.
func saving(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), commitWait)
}

func (b *Build) onBranch(ctx context.Context) error {
	ctx, cancel := saving(ctx)
	defer cancel()
	branch, err := git.Branch(ctx, b.project.Path)
	if err != nil {
		return err
	}
	if branch == b.record.Branch {
		return nil
	}
	if branch == "" {
		branch = "a single commit"
	}
	return failure{fmt.Errorf("the project is no longer on the branch %s but on %s, so nothing was committed", b.record.Branch, branch)}
}

// commit saves all work on the branch of the build and records where the branch is now.
func (b *Build) commit(ctx context.Context, message string) error {
	// A check runs code of the project, so it can switch branches just like the agent.
	if err := b.onBranch(ctx); err != nil {
		return err
	}
	ctx, cancel := saving(ctx)
	defer cancel()
	if err := git.CommitAll(ctx, b.project.Path, "factory: "+message); err != nil {
		// The user has to know that work was not saved, also when the build was stopped.
		return failure{fmt.Errorf("the work could not be committed: %w", err)}
	}
	commit, err := git.Head(ctx, b.project.Path)
	if err != nil {
		return err
	}
	if n := len(b.record.Attempts); n > 0 && commit != b.record.Commit {
		b.record.Attempts[n-1].Commit = commit
	}
	b.record.Commit = commit
	return nil
}

func (b *Build) changed() error {
	err := b.save()
	b.report.Changed()
	return err
}
