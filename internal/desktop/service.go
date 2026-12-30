// Package desktop connects the core packages to the Wails window.
package desktop

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/build"
	"umbra-factory/internal/deploy"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/overview"
	"umbra-factory/internal/project"
	"umbra-factory/internal/publish"
	"umbra-factory/internal/settings"
	"umbra-factory/internal/spec"
)

// Service holds the methods that the frontend can call.
type Service struct {
	Core
	quit     *Quit
	warnings []string
}

// Core are the parts of the factory that the service passes calls on to.
type Core struct {
	Projects   *project.Manager
	Settings   *settings.Manager
	Chats      *spec.Chats
	Questions  *spec.Chats
	Approvals  *goals.Approvals
	Builds     *build.Builder
	Deploys    *deploy.Deployer
	Publishes  *publish.Publisher
	Operations *factory.Factory
	Overview   *overview.Overview
}

// NewService takes the warnings of the launch, which the frontend shows.
func NewService(core Core, quit *Quit, warnings []string) *Service {
	return &Service{Core: core, quit: quit, warnings: warnings}
}

func (s *Service) StartupWarnings() []string {
	return s.warnings
}

// SetUnsaved tells whether the frontend holds edits that quitting would lose.
func (s *Service) SetUnsaved(unsaved bool) {
	s.quit.unsaved.Store(unsaved)
}

// PickFolder asks the user for a folder and returns "" when they cancel.
func (s *Service) PickFolder(title string) (string, error) {
	app := application.Get()
	return app.Dialog.OpenFile().
		SetTitle(title).
		SetMessage(title).
		SetButtonText("Choose").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true).
		AttachToWindow(app.Window.Current()).
		PromptForSingleSelection()
}

// ProjectStatuses returns every project with where it is in the factory.
func (s *Service) ProjectStatuses() ([]overview.Status, error) {
	return s.Overview.List()
}

func (s *Service) CreateProject(ctx context.Context, parent, name string) (project.Project, error) {
	return s.Projects.Create(ctx, parent, name)
}

func (s *Service) AddProject(ctx context.Context, path string, confirmed bool) (project.AddResult, error) {
	return s.Projects.Add(ctx, path, confirmed)
}

func (s *Service) RemoveProject(id string) error {
	return s.Projects.Remove(id)
}

func (s *Service) ReadFile(id, name string) (project.File, error) {
	return s.Projects.ReadFile(id, name)
}

func (s *Service) SaveFile(id, name, text, baseHash string) (project.SaveResult, error) {
	return s.Projects.SaveFile(id, name, text, baseHash)
}

func (s *Service) LoadSettings() (settings.Settings, error) {
	return s.Settings.Load()
}

func (s *Service) SaveSettings(all settings.Settings) error {
	return s.Settings.Save(all)
}

// FindCLI returns the path of a CLI on the user's PATH, or "" when it is not there.
func (s *Service) FindCLI(cli agent.CLI) (string, error) {
	return agent.Find(cli)
}

// CLIVersion checks a path by running the CLI's version command.
func (s *Service) CLIVersion(ctx context.Context, path string) (string, error) {
	return agent.Version(ctx, path)
}

func (s *Service) LoadProjectSettings(id string) (settings.Project, error) {
	return s.Settings.LoadProject(id)
}

func (s *Service) SaveProjectSettings(id string, p settings.Project) error {
	return s.Settings.SaveProject(id, p)
}

// ChatTranscript returns the entries after those that the frontend already has.
func (s *Service) ChatTranscript(id string, skip int) ([]spec.Entry, error) {
	return s.Chats.Transcript(id, skip)
}

// SendMessage returns once the message is in the transcript, or with the reason why it cannot be sent.
func (s *Service) SendMessage(id, message string) error {
	return s.start(id, factory.Chat, func(ctx context.Context) (runner, error) {
		return s.Chats.Begin(ctx, id, message)
	})
}

func (s *Service) StartChatOver(id string) error {
	return s.startOver(id, factory.Chat, s.Chats)
}

// QuestionTranscript is ChatTranscript for the general chat.
func (s *Service) QuestionTranscript(id string, skip int) ([]spec.Entry, error) {
	return s.Questions.Transcript(id, skip)
}

// SendQuestion is SendMessage for the general chat.
func (s *Service) SendQuestion(id, message string) error {
	return s.start(id, factory.Question, func(ctx context.Context) (runner, error) {
		return s.Questions.Begin(ctx, id, message)
	})
}

func (s *Service) StartQuestionsOver(id string) error {
	return s.startOver(id, factory.Question, s.Questions)
}

// startOver is an operation too, so that it cannot get in the way of a reply.
func (s *Service) startOver(id string, kind factory.Kind, chats *spec.Chats) error {
	done := make(chan error, 1)
	err := s.Operations.Start(id, kind, func(context.Context, factory.Report) error {
		done <- chats.StartOver(id)
		return nil
	})
	if err != nil {
		return err
	}
	return <-done
}

func (s *Service) ReviewSpec(id string) (goals.Review, error) {
	return s.Approvals.Review(id)
}

// ApproveSpec takes the hashes of the files that were on screen.
func (s *Service) ApproveSpec(id, specHash, goalsHash string) (goals.ApproveResult, error) {
	// A running build would take a new approval for a manipulated one, and a reply may still change the files.
	if s.Operations.IsActive(id) {
		return goals.ApproveResult{}, factory.ErrBusy
	}
	return s.Approvals.Approve(id, specHash, goalsHash)
}

// RestoreSpec puts the approved files back. It takes the hashes of the files that were on screen.
func (s *Service) RestoreSpec(id, specHash, goalsHash string) (goals.Review, error) {
	if s.Operations.IsActive(id) {
		return goals.Review{}, factory.ErrBusy
	}
	return s.Approvals.Restore(id, specHash, goalsHash)
}

func (s *Service) ActiveOperations() factory.Snapshot {
	return s.Operations.Snapshot()
}

func (s *Service) StopOperation(id string) {
	s.Operations.Stop(id)
}

func (s *Service) PreviewBuild(ctx context.Context, id string) (build.Start, error) {
	return s.Builds.Preview(ctx, id)
}

// StartBuild returns once the build has its branch, or with the reason why it cannot start.
func (s *Service) StartBuild(id string) error {
	return s.start(id, factory.Build, func(ctx context.Context) (runner, error) {
		return s.Builds.Begin(ctx, id)
	})
}

// runner is an operation that has begun.
type runner interface {
	Run(ctx context.Context, report factory.Report) error
}

// start returns once the operation has begun, or with the reason why it cannot.
func (s *Service) start(id string, kind factory.Kind, begin func(ctx context.Context) (runner, error)) error {
	begun := make(chan error, 1)
	err := s.Operations.Start(id, kind, func(ctx context.Context, report factory.Report) error {
		operation, err := begin(ctx)
		begun <- err
		if err != nil {
			return nil
		}
		return operation.Run(ctx, report)
	})
	if err != nil {
		return err
	}
	return <-begun
}

func (s *Service) ListBuilds(id string) ([]build.Record, error) {
	return s.Builds.List(id)
}

// BuildLog returns the log of a build after the entries that the frontend already has.
func (s *Service) BuildLog(id, buildID string, skip int) ([]build.LogEntry, error) {
	return s.Builds.Log(id, buildID, skip)
}

func (s *Service) CheckOutput(id, buildID string, attempt int, goal string) (string, error) {
	return s.Builds.CheckOutput(id, buildID, attempt, goal)
}

func (s *Service) PreviewDeploy(ctx context.Context, id string) (deploy.Plan, error) {
	return s.Deploys.Preview(ctx, id)
}

// StartDeploy is the approval of one run. It takes the hash of the instructions and the commit that
// were on screen, and returns once the deploy is recorded, or with the reason why nothing ran.
func (s *Service) StartDeploy(id, instructionsHash, commit string) error {
	return s.start(id, factory.Deploy, func(ctx context.Context) (runner, error) {
		return s.Deploys.Begin(ctx, id, instructionsHash, commit)
	})
}

func (s *Service) ListDeploys(id string) ([]deploy.Record, error) {
	return s.Deploys.List(id)
}

// DeployLog returns the log of a deploy after the entries that the frontend already has.
func (s *Service) DeployLog(id, deployID string, skip int) ([]deploy.LogEntry, error) {
	return s.Deploys.Log(id, deployID, skip)
}

// DeployInstructions returns the text that was approved for a deploy.
func (s *Service) DeployInstructions(id, deployID string) (string, error) {
	return s.Deploys.Instructions(id, deployID)
}

func (s *Service) PreviewPublish(ctx context.Context, id string) (publish.Plan, error) {
	return s.Publishes.Preview(ctx, id)
}

// StartPublish takes the plan that was on screen, and returns once the push starts, or with the reason
// why nothing was pushed.
func (s *Service) StartPublish(id string, shown publish.Plan) error {
	return s.start(id, factory.Publish, func(ctx context.Context) (runner, error) {
		return s.Publishes.Begin(ctx, id, shown)
	})
}

// LastPublish returns the result of the last push, or null when there was none.
func (s *Service) LastPublish(id string) (*publish.Result, error) {
	return s.Publishes.Last(id)
}
