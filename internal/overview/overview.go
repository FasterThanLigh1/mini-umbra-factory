// Package overview tells where every project is in the factory, from its files and active operation.
package overview

import (
	"umbra-factory/internal/build"
	"umbra-factory/internal/deploy"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/project"
)

type State string

const (
	// Missing means that the project folder is not there.
	Missing State = "missing"
	// Unreadable means that the files of the project could not be read. Reason says why.
	Unreadable State = "unreadable"
	// Drafting means that there is no valid spec yet.
	Drafting State = "drafting"
	// Replying means that the agent works on a reply in the spec chat.
	Replying State = "replying"
	// Reviewing means that the spec and goals wait for approval.
	Reviewing State = "reviewing"
	// Ready means approved, but not built since.
	Ready       State = "ready"
	Working     State = "working"
	Checking    State = "checking"
	BuildFailed State = "build-failed"
	// Passed means that a deploy can be approved.
	Passed       State = "passed"
	Deploying    State = "deploying"
	DeployFailed State = "deploy-failed"
	Deployed     State = "deployed"
)

// End is how a build or deploy ended that did not succeed.
type End string

const (
	Failed      End = "failed"
	Stopped     End = "stopped"
	Interrupted End = "interrupted"
)

// Status is where one project is.
type Status struct {
	Project project.Project `json:"project"`
	State   State           `json:"state"`
	// Active tells that there is an operation that can be stopped.
	Active bool `json:"active"`
	// Answering tells that the agent works on a reply in the general chat. State is where the project
	// is apart from that.
	Answering bool `json:"answering"`
	// Pushing tells that the work is being pushed, in the same way.
	Pushing bool `json:"pushing"`
	// Attempt is 0 for the checks before the first attempt. It is set for Working and Checking only.
	Attempt     int `json:"attempt"`
	MaxAttempts int `json:"maxAttempts"`
	// End is set for BuildFailed and DeployFailed only.
	End    End    `json:"end"`
	Reason string `json:"reason"`
}

// Overview reads the state of the projects. It stores nothing itself.
type Overview struct {
	projects   *project.Manager
	approvals  *goals.Approvals
	builds     *build.Builder
	deploys    *deploy.Deployer
	operations *factory.Factory
}

func New(
	projects *project.Manager,
	approvals *goals.Approvals,
	builds *build.Builder,
	deploys *deploy.Deployer,
	operations *factory.Factory,
) *Overview {
	return &Overview{projects: projects, approvals: approvals, builds: builds, deploys: deploys, operations: operations}
}

// List returns the status of every project, in the order of the project list.
func (o *Overview) List() ([]Status, error) {
	// The operations come first: one that ends while the records are read still counts as active.
	active := map[string]factory.Kind{}
	for _, operation := range o.operations.Snapshot().Active {
		active[operation.Project] = operation.Kind
	}
	projects, err := o.projects.List()
	if err != nil {
		return nil, err
	}
	list := []Status{}
	for _, p := range projects {
		status, err := o.read(p, active[p.ID])
		if err != nil {
			// One broken project must not hide the others.
			status = Status{State: Unreadable, Reason: err.Error()}
		}
		status.Project = p
		status.Active = active[p.ID] != ""
		status.Answering = active[p.ID] == factory.Question
		status.Pushing = active[p.ID] == factory.Publish
		list = append(list, status)
	}
	return list, nil
}

func (o *Overview) read(p project.Project, operation factory.Kind) (Status, error) {
	if p.Missing {
		return Status{State: Missing}, nil
	}
	if operation == factory.Chat {
		return Status{State: Replying}, nil
	}
	// A record can say that it runs although nothing does, when its end could not be saved.
	runs := func() bool {
		if operation == factory.Question || operation == factory.Publish {
			return false
		}
		return operation != "" || o.operations.IsActive(p.ID)
	}

	var latest build.Record
	builds, err := o.builds.List(p.ID)
	if err != nil {
		return Status{}, err
	}
	if len(builds) > 0 {
		latest = builds[0]
	}
	if latest.State == build.Running {
		if runs() {
			state := Checking
			if latest.Phase == build.Working {
				state = Working
			}
			return Status{State: state, Attempt: len(latest.Attempts), MaxAttempts: latest.MaxAttempts}, nil
		}
		latest.State = build.Interrupted
	}

	var shipped deploy.Record
	deploys, err := o.deploys.List(p.ID)
	if err != nil {
		return Status{}, err
	}
	if len(deploys) > 0 {
		shipped = deploys[0]
	}
	if shipped.State == deploy.Running {
		if runs() {
			return Status{State: Deploying}, nil
		}
		shipped.State = deploy.Interrupted
	}

	review, err := o.approvals.Review(p.ID)
	if err != nil {
		return Status{}, err
	}
	switch {
	case review.Problem != "":
		return Status{State: Drafting}, nil
	case review.State != goals.Approved:
		return Status{State: Reviewing}, nil
	}
	contract, err := o.approvals.Load(p.ID)
	if err != nil {
		return Status{}, err
	}
	// Results for an earlier version of the spec say nothing about this one.
	if latest.ID == "" || latest.Contract != contract.Hash() {
		return Status{State: Ready}, nil
	}

	switch latest.State {
	case build.Passed:
	case build.Stopped:
		return Status{State: BuildFailed, End: Stopped, Reason: latest.Reason}, nil
	case build.Interrupted:
		return Status{State: BuildFailed, End: Interrupted, Reason: latest.Reason}, nil
	default:
		return Status{State: BuildFailed, End: Failed, Reason: latest.Reason}, nil
	}
	if shipped.Build != latest.ID {
		return Status{State: Passed}, nil
	}
	switch shipped.State {
	case deploy.Finished:
		return Status{State: Deployed}, nil
	case deploy.Stopped:
		return Status{State: DeployFailed, End: Stopped, Reason: shipped.Reason}, nil
	case deploy.Interrupted:
		return Status{State: DeployFailed, End: Interrupted, Reason: shipped.Reason}, nil
	default:
		return Status{State: DeployFailed, End: Failed, Reason: shipped.Reason}, nil
	}
}
