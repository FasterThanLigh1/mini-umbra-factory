package overview

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"umbra-factory/internal/build"
	"umbra-factory/internal/deploy"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/project"
	"umbra-factory/internal/store"
)

func TestMain(m *testing.M) {
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		if err := os.Setenv(name, value); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

const goalsText = `{"version": 1, "goals": [{"id": "a", "title": "A", "check": "true"}]}`

type fixture struct {
	*testing.T
	store      *store.Store
	projects   *project.Manager
	approvals  *goals.Approvals
	operations *factory.Factory
	overview   *Overview
	project    project.Project
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{T: t, store: store.New(t.TempDir())}
	f.operations = factory.New(func(factory.Event) {}, func() (func(), error) { return func() {}, nil })
	f.projects = project.NewManager(f.store, f.operations.IsActive)
	f.approvals = goals.NewApprovals(f.store, f.projects)
	builds := build.New(f.store, f.projects, f.approvals, nil, nil)
	deploys := deploy.New(f.store, f.projects, f.approvals, builds, nil, nil)
	f.overview = New(f.projects, f.approvals, builds, deploys, f.operations)
	f.project = f.create("game")
	t.Cleanup(f.operations.StopAll)
	return f
}

func (f *fixture) create(name string) project.Project {
	f.Helper()
	p, err := f.projects.Create(context.Background(), f.TempDir(), name)
	if err != nil {
		f.Fatal(err)
	}
	return p
}

func (f *fixture) write(name, text string) {
	f.Helper()
	if err := os.WriteFile(filepath.Join(f.project.Path, project.Folder, name), []byte(text), 0o644); err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) draft() {
	f.write(project.SpecFile, "the spec")
	f.write(project.GoalsFile, goalsText)
}

// approve returns the hash of what was approved.
func (f *fixture) approve() string {
	f.Helper()
	f.draft()
	review, err := f.approvals.Review(f.project.ID)
	if err != nil {
		f.Fatal(err)
	}
	if result, err := f.approvals.Approve(f.project.ID, review.Spec.Hash, review.Goals.Hash); err != nil || !result.Approved {
		f.Fatalf("not approved: %+v, %v", result, err)
	}
	contract, err := f.approvals.Load(f.project.ID)
	if err != nil {
		f.Fatal(err)
	}
	return contract.Hash()
}

func (f *fixture) save(name string, record any) {
	f.Helper()
	if err := f.store.WriteJSON(filepath.Join("projects", f.project.ID, name), record); err != nil {
		f.Fatal(err)
	}
}

const buildID = "20261227-100000"

func (f *fixture) build(record build.Record) {
	record.ID = buildID
	f.save("builds/"+buildID+"/build.json", record)
}

func (f *fixture) deploy(record deploy.Record) {
	record.ID = "20261227-110000.000"
	f.save("deploys/"+record.ID+"/deploy.json", record)
}

// run keeps an operation active until the test ends.
func (f *fixture) run(kind factory.Kind) {
	f.Helper()
	err := f.operations.Start(f.project.ID, kind, func(ctx context.Context, _ factory.Report) error {
		<-ctx.Done()
		return nil
	})
	if err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) status() Status {
	f.Helper()
	list, err := f.overview.List()
	if err != nil || len(list) == 0 {
		f.Fatalf("got %+v, %v", list, err)
	}
	return list[0]
}

// TestStates has a case for every row of the table in design.md.
func TestStates(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(f *fixture)
		want    Status
	}{
		"no spec": {func(*fixture) {}, Status{State: Drafting}},
		"invalid goals": {func(f *fixture) {
			f.draft()
			f.write(project.GoalsFile, "{}")
		}, Status{State: Drafting}},
		"reply": {func(f *fixture) { f.run(factory.Chat) }, Status{State: Replying, Active: true}},
		"answer": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.run(factory.Question)
		}, Status{State: Passed, Active: true, Answering: true}},
		"answer after a build that did not end well": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Running, Phase: build.Working})
			f.run(factory.Question)
		}, Status{State: BuildFailed, End: Interrupted, Active: true, Answering: true}},
		"push": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.run(factory.Publish)
		}, Status{State: Passed, Active: true, Pushing: true}},
		"push after a deploy that did not end well": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: buildID, State: deploy.Running})
			f.run(factory.Publish)
		}, Status{State: DeployFailed, End: Interrupted, Active: true, Pushing: true}},
		"waiting for spec approval": {func(f *fixture) { f.draft() }, Status{State: Reviewing}},
		"approved":                  {func(f *fixture) { f.approve() }, Status{State: Ready}},
		"agent working": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Running, Phase: build.Working, MaxAttempts: 5, Attempts: make([]build.Attempt, 2)})
			f.run(factory.Build)
		}, Status{State: Working, Active: true, Attempt: 2, MaxAttempts: 5}},
		"checks running": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Running, Phase: build.Checking, MaxAttempts: 5})
			f.run(factory.Build)
		}, Status{State: Checking, Active: true, MaxAttempts: 5}},
		"build failed": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Failed, Reason: "why"})
		}, Status{State: BuildFailed, End: Failed, Reason: "why"}},
		"build stopped": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Stopped})
		}, Status{State: BuildFailed, End: Stopped}},
		"build interrupted": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Interrupted})
		}, Status{State: BuildFailed, End: Interrupted}},
		"passed": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
		}, Status{State: Passed}},
		"deploying": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: buildID, State: deploy.Running})
			f.run(factory.Deploy)
		}, Status{State: Deploying, Active: true}},
		"deploy failed": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: buildID, State: deploy.Failed, Reason: "why"})
		}, Status{State: DeployFailed, End: Failed, Reason: "why"}},
		"deploy stopped": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: buildID, State: deploy.Stopped})
		}, Status{State: DeployFailed, End: Stopped}},
		"deploy interrupted": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: buildID, State: deploy.Interrupted})
		}, Status{State: DeployFailed, End: Interrupted}},
		"deploy finished": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: buildID, State: deploy.Finished})
		}, Status{State: Deployed}},
		"spec changed after a build": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.write(project.SpecFile, "another spec")
		}, Status{State: Reviewing}},
		"another spec approved after a build": {func(f *fixture) {
			f.approve()
			f.build(build.Record{Contract: "of another spec", State: build.Failed})
		}, Status{State: Ready}},
		"built again after a deploy": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: "20261226-100000", State: deploy.Finished})
		}, Status{State: Passed}},
		"build says it runs, but nothing does": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Running, Phase: build.Working})
		}, Status{State: BuildFailed, End: Interrupted}},
		"deploy says it runs, but nothing does": {func(f *fixture) {
			f.build(build.Record{Contract: f.approve(), State: build.Passed})
			f.deploy(deploy.Record{Build: buildID, State: deploy.Running})
		}, Status{State: DeployFailed, End: Interrupted}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			test.prepare(f)
			test.want.Project = f.project
			if got := f.status(); got != test.want {
				t.Errorf("got  %+v\nwant %+v", got, test.want)
			}
		})
	}
}

func TestOneBadProjectDoesNotHideOthers(t *testing.T) {
	f := newFixture(t)
	f.write(project.SpecFile, "not \xff text")
	missing := f.create("gone")
	f.create("site")
	if err := os.RemoveAll(missing.Path); err != nil {
		t.Fatal(err)
	}
	list, err := f.overview.List()
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]Status{}
	for _, status := range list {
		states[status.Project.Name] = status
	}
	if got := states["game"]; got.State != Unreadable || got.Reason == "" {
		t.Errorf("game: got %+v", got)
	}
	if states["gone"].State != Missing || states["site"].State != Drafting {
		t.Errorf("got %+v", states)
	}
}
