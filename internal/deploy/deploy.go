// Package deploy runs the deploy instructions once, after the user approved exactly what will run.
package deploy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/build"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/git"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/proc"
	"umbra-factory/internal/project"
	"umbra-factory/internal/settings"
	"umbra-factory/internal/store"
)

// Deployer starts deploys and reads the records of earlier ones.
type Deployer struct {
	store     *store.Store
	projects  *project.Manager
	approvals *goals.Approvals
	builds    *build.Builder
	choose    func(ctx context.Context, id string) (settings.Choice, error)
	newRunner func(agent.CLI, agent.Config) agent.Runner
}

// New takes the function that chooses the CLI of a project and the one that makes a runner for it.
func New(
	s *store.Store,
	projects *project.Manager,
	approvals *goals.Approvals,
	builds *build.Builder,
	choose func(ctx context.Context, id string) (settings.Choice, error),
	newRunner func(agent.CLI, agent.Config) agent.Runner,
) *Deployer {
	return &Deployer{store: s, projects: projects, approvals: approvals, builds: builds, choose: choose, newRunner: newRunner}
}

// Plan is what the user sees before approving a deploy.
type Plan struct {
	// Branch is empty when a commit is checked out directly.
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	// Build is the build that proved the commit.
	Build        string       `json:"build"`
	Instructions project.File `json:"instructions"`
	// Changes are the uncommitted files, which are not part of what passed.
	Changes []string `json:"changes"`
	// Problem says why a deploy cannot start, apart from the state of the CLI.
	Problem string `json:"problem"`
}

// Preview shows what a deploy would run, without changing anything.
func (d *Deployer) Preview(ctx context.Context, id string) (Plan, error) {
	p, err := d.projects.Get(id)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Changes: []string{}}
	if p.Missing {
		plan.Problem = "The project folder is missing"
		return plan, nil
	}
	if plan.Instructions, err = d.projects.ReadFile(id, project.DeployFile); err != nil {
		return Plan{}, err
	}
	builds, err := d.builds.List(id)
	if err != nil {
		return Plan{}, err
	}
	if len(builds) == 0 {
		plan.Problem = "There is no build that passed yet"
		return plan, nil
	}
	latest := builds[0]
	plan.Build = latest.ID
	switch latest.State {
	case build.Passed:
	case build.Running:
		plan.Problem = "The latest build is still running"
		return plan, nil
	default:
		plan.Problem = "The latest build did not pass"
		return plan, nil
	}

	if plan.Branch, err = git.Branch(ctx, p.Path); err != nil {
		return Plan{}, err
	}
	if plan.Commit, err = git.Head(ctx, p.Path); err != nil {
		return Plan{}, err
	}
	changes, err := git.Changes(ctx, p.Path)
	if err != nil {
		return Plan{}, err
	}
	plan.Changes = append(plan.Changes, changes...)
	same, err := d.sameContract(id, latest.Contract)
	if err != nil {
		return Plan{}, err
	}
	switch {
	case !same:
		plan.Problem = "The spec or goals changed after the latest build"
	case plan.Commit != latest.Commit:
		plan.Problem = fmt.Sprintf("The commit that passed, %.7s, is not checked out", latest.Commit)
	case len(changes) > 0:
		plan.Problem = fmt.Sprintf("There are uncommitted changes on top of %.7s, the commit that passed", latest.Commit)
	case strings.TrimSpace(plan.Instructions.Text) == "":
		plan.Problem = "deploy.md is missing or empty"
	}
	return plan, nil
}

// sameContract reports whether the files in the project and their approval are those of the build.
func (d *Deployer) sameContract(id, contract string) (bool, error) {
	review, err := d.approvals.Review(id)
	if err != nil || review.State != goals.Approved {
		return false, err
	}
	approved, err := d.approvals.Load(id)
	if err != nil {
		return false, err
	}
	return approved.Hash() == contract, nil
}

// Deploy is one approved deploy that is ready to run.
type Deploy struct {
	*Deployer
	project      project.Project
	instructions string
	runner       agent.Runner
	timeout      time.Duration
	record       Record
}

// Begin takes the hash of the instructions and the commit that were on screen when the user approved.
// An error is a reason for the user, and nothing has run.
func (d *Deployer) Begin(ctx context.Context, id, instructionsHash, commit string) (*Deploy, error) {
	plan, err := d.Preview(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Problem != "" {
		return nil, errors.New(strings.Join(append([]string{plan.Problem}, plan.Changes...), "\n"))
	}
	if plan.Instructions.Hash != instructionsHash {
		return nil, errors.New("deploy.md changed after it was shown, so nothing ran. Read the new instructions before you approve them")
	}
	if plan.Commit != commit {
		return nil, errors.New("Another commit was checked out after this was shown, so nothing ran. Check it before you approve it")
	}
	p, err := d.projects.Get(id)
	if err != nil {
		return nil, err
	}
	choice, err := d.choose(ctx, id)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	run := &Deploy{
		Deployer:     d,
		project:      p,
		instructions: plan.Instructions.Text,
		runner:       d.newRunner(choice.CLI, choice.Config),
		timeout:      time.Duration(choice.Limits.TimeoutMinutes) * time.Minute,
		record: Record{
			ID:       now.Format(idFormat),
			State:    Running,
			Approved: now,
			CLI:      choice.CLI,
			Build:    plan.Build,
			Branch:   plan.Branch,
			Commit:   plan.Commit,
		},
	}
	// The instructions come first, so that there is no record of a deploy without them.
	if err := d.store.WriteFile(run.file(instructionsFile), []byte(run.instructions)); err != nil {
		return nil, err
	}
	return run, run.save()
}

// Run runs the agent once. The outcome is in the record. The error is only set when the factory
// itself failed, not when the agent fails or the user stops it.
func (d *Deploy) Run(ctx context.Context, report factory.Report) error {
	report.Changed()
	log, err := d.store.OpenLog(d.file(logFile))
	if err != nil {
		return d.end(report, Failed, "The agent did not run: "+err.Error(), err)
	}
	var logErr error
	// Unlike a build, a deploy may push, so the push block is not set.
	result, runErr := d.runner.Run(ctx, agent.Request{
		Folder:  d.project.Path,
		Prompt:  d.prompt(),
		Timeout: d.timeout,
	}, func(event agent.Event) {
		logErr = errors.Join(logErr, log.Append(LogEntry{Time: time.Now(), Event: event}))
		report.Output(event)
	})
	d.record.Summary, d.record.CostUSD = result.Text, result.CostUSD
	state, reason := Finished, ""
	switch {
	case runErr == nil:
	case errors.Is(runErr, proc.ErrStopped):
		state = Stopped
	case errors.Is(runErr, proc.ErrTimedOut):
		state, reason = Failed, fmt.Sprintf("The agent did not finish within the time limit of %d minutes", int(d.timeout.Minutes()))
	default:
		state, reason = Failed, runErr.Error()
	}
	return d.end(report, state, reason, errors.Join(logErr, log.Close()))
}

func (d *Deploy) end(report factory.Report, state State, reason string, err error) error {
	ended := time.Now()
	d.record.State, d.record.Reason, d.record.Ended = state, reason, &ended
	err = errors.Join(err, d.save())
	report.Changed()
	return err
}

func (d *Deploy) prompt() string {
	branch := d.record.Branch
	if branch == "" {
		branch = "none, the commit is checked out directly"
	}
	return fmt.Sprintf(`Deploy this project by following the instructions below. The user approved exactly these instructions for this one run.

- Do only what the instructions say. Do not fix or change the project's code.
- Nobody can answer questions during the run.
- When a step fails and the instructions do not say what to do, stop. Do not improvise.
- End with a short report: what was done, where the result is, and what failed or was skipped.

Project: %s
Branch: %s
Commit: %s

# Instructions

%s
`, d.project.Name, branch, d.record.Commit, d.instructions)
}
