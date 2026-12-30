// Package publish pushes the commit of a passed build to the remote repository, and opens a pull request
// when it does not go straight to the main branch.
package publish

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"umbra-factory/internal/build"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/git"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/proc"
	"umbra-factory/internal/project"
	"umbra-factory/internal/settings"
	"umbra-factory/internal/store"
)

// timeout is for each command, since a push hook may run tests.
const timeout = 5 * time.Minute

// Publisher pushes finished work and remembers the last result of each project.
type Publisher struct {
	store     *store.Store
	projects  *project.Manager
	approvals *goals.Approvals
	builds    *build.Builder
	settings  *settings.Manager
}

func New(
	s *store.Store,
	projects *project.Manager,
	approvals *goals.Approvals,
	builds *build.Builder,
	config *settings.Manager,
) *Publisher {
	return &Publisher{store: s, projects: projects, approvals: approvals, builds: builds, settings: config}
}

// Plan is what the user sees before pushing. It is comparable, to notice when it changed since.
type Plan struct {
	Commit string `json:"commit"`
	// Remote is the address of origin, without a login.
	Remote     string `json:"remote"`
	PushBranch string `json:"pushBranch"`
	MainBranch string `json:"mainBranch"`
	// PullRequest tells that one is opened after the push, with this title and description.
	PullRequest bool   `json:"pullRequest"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Problem says why nothing can be pushed.
	Problem string `json:"problem"`
}

// Preview shows what would be pushed and where, without contacting the remote.
func (p *Publisher) Preview(ctx context.Context, id string) (Plan, error) {
	target, err := p.projects.Get(id)
	if err != nil {
		return Plan{}, err
	}
	if target.Missing {
		return Plan{Problem: "The project folder is missing"}, nil
	}
	config, err := p.settings.LoadProject(id)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{PushBranch: config.PushBranch, MainBranch: config.MainBranch}
	builds, err := p.builds.List(id)
	if err != nil {
		return Plan{}, err
	}
	if len(builds) == 0 {
		plan.Problem = "There is no build that passed yet"
		return plan, nil
	}
	latest := builds[0]
	switch latest.State {
	case build.Passed:
	case build.Running:
		plan.Problem = "The latest build is still running"
		return plan, nil
	default:
		plan.Problem = "The latest build did not pass"
		return plan, nil
	}
	plan.Commit = latest.Commit

	remote, err := git.OriginURL(ctx, target.Path)
	if errors.Is(err, git.ErrNoOrigin) {
		plan.Problem = "The repository has no remote named origin. Add one in a terminal with: git remote add origin <address>"
		return plan, nil
	}
	if err != nil {
		return Plan{}, err
	}
	plan.Remote = withoutLogin(remote)
	if plan.PushBranch == "" {
		plan.Problem = "No push branch is set for this project"
		return plan, nil
	}
	if plan.PushBranch == plan.MainBranch {
		return plan, nil
	}
	plan.PullRequest = true
	if plan.Title, err = p.title(id, target.Name, latest.Contract); err != nil {
		return Plan{}, err
	}
	plan.Description = describe(latest.Goals)
	return plan, nil
}

// title is the first heading of the spec that was built, or the project name when that spec is gone.
func (p *Publisher) title(id, name, contract string) (string, error) {
	approved, err := p.approvals.Load(id)
	if errors.Is(err, goals.ErrNotApproved) || errors.Is(err, goals.ErrTampered) {
		return name, nil
	}
	if err != nil {
		return "", err
	}
	if approved.Hash() != contract {
		return name, nil
	}
	for line := range strings.Lines(approved.Spec) {
		text := strings.TrimLeft(line, "#")
		if heading := strings.TrimSpace(text); text != line && strings.HasPrefix(text, " ") && heading != "" {
			return heading, nil
		}
	}
	return name, nil
}

func describe(passed []goals.Goal) string {
	var text strings.Builder
	text.WriteString("Goals that passed:\n\n")
	for _, goal := range passed {
		fmt.Fprintf(&text, "- %s\n", goal.Title)
	}
	return text.String()
}

// Result is how the last push of a project ended.
type Result struct {
	Time       time.Time `json:"time"`
	Commit     string    `json:"commit"`
	PushBranch string    `json:"pushBranch"`
	MainBranch string    `json:"mainBranch"`
	// Pushed tells that the commit is on the remote, even when the pull request failed after that.
	Pushed bool `json:"pushed"`
	// URL is the address of the pull request.
	URL   string `json:"url"`
	Error string `json:"error"`
}

func file(id string) string {
	return filepath.Join("projects", id, "publish.json")
}

// Last returns the result of the last push, or nil when there was none.
func (p *Publisher) Last(id string) (*Result, error) {
	var result Result
	err := p.store.ReadJSON(file(id), &result)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Publish is one push that the user asked for and that is ready to run.
type Publish struct {
	*Publisher
	project project.Project
	plan    Plan
}

// Begin takes the plan that was on screen when the user pressed the button.
// An error is a reason for the user, and nothing was pushed.
func (p *Publisher) Begin(ctx context.Context, id string, shown Plan) (*Publish, error) {
	plan, err := p.Preview(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Problem != "" {
		return nil, errors.New(plan.Problem)
	}
	if plan != shown {
		return nil, errors.New("The commit or the target changed after it was shown, so nothing was pushed. Check it and push again")
	}
	target, err := p.projects.Get(id)
	if err != nil {
		return nil, err
	}
	if plan.PullRequest {
		if err := checkGitHub(ctx, target.Path, plan.Remote); err != nil {
			return nil, err
		}
	}
	return &Publish{Publisher: p, project: target, plan: plan}, nil
}

// Run pushes, and opens the pull request when there should be one. The outcome is in the stored result.
// The error is only set when that could not be stored.
func (p *Publish) Run(ctx context.Context, report factory.Report) error {
	report.Changed()
	result := Result{Commit: p.plan.Commit, PushBranch: p.plan.PushBranch, MainBranch: p.plan.MainBranch}
	err := git.Push(ctx, p.project.Path, p.plan.Commit, p.plan.PushBranch, timeout)
	if err != nil {
		result.Error = p.explain(err)
		return p.save(report, result)
	}
	result.Pushed = true
	if !p.plan.PullRequest {
		return p.save(report, result)
	}
	// The push must not be forgotten when the app ends before the pull request is there.
	saveErr := p.save(report, result)
	if result.URL, err = pullRequest(ctx, p.project.Path, p.plan); err != nil {
		result.Error = p.explain(err)
	}
	return errors.Join(saveErr, p.save(report, result))
}

func (p *Publish) save(report factory.Report, result Result) error {
	result.Time = time.Now()
	err := p.store.WriteJSON(file(p.project.ID), result)
	report.Changed()
	return err
}

func (p *Publish) explain(err error) string {
	switch {
	case errors.Is(err, git.ErrBehind):
		return fmt.Sprintf("%s on the remote has commits that this build does not contain, so nothing was pushed. "+
			"Bring them into your project and build again, or use another push branch", p.plan.PushBranch)
	case errors.Is(err, proc.ErrStopped):
		return "You stopped it before it finished"
	case errors.Is(err, proc.ErrTimedOut):
		return fmt.Sprintf("It did not finish within %d minutes", int(timeout.Minutes()))
	default:
		return err.Error()
	}
}
