package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/awake"
	"umbra-factory/internal/build"
	"umbra-factory/internal/deploy"
	"umbra-factory/internal/desktop"
	"umbra-factory/internal/factory"
	"umbra-factory/internal/goals"
	"umbra-factory/internal/overview"
	"umbra-factory/internal/project"
	"umbra-factory/internal/publish"
	"umbra-factory/internal/settings"
	"umbra-factory/internal/spec"
	"umbra-factory/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	appData, err := store.Default()
	if err != nil {
		log.Fatal(err)
	}
	var warnings []string
	if err := settings.LoadEnvironment(context.Background()); err != nil {
		warnings = append(warnings, "Tools and keys from your shell profile may be missing: "+err.Error())
	}

	operations := factory.New(desktop.Emit, awake.Hold)
	quit := desktop.NewQuit(operations)
	var window *application.WebviewWindow

	// A second instance ends inside New, before it could touch the files of the first one.
	app := application.New(application.Options{
		Name:        "Umbra Factory",
		Description: "Personal software factory for hobby projects",
		ShouldQuit:  quit.ShouldQuit,
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "app.umbrafactory.desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { window.Restore(); window.Focus() },
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	if err := factory.Recover(appData); err != nil {
		warnings = append(warnings, "Some records of earlier runs cannot be read: "+err.Error())
	}
	config := settings.NewManager(appData)
	if _, err := config.Detect(); err != nil {
		warnings = append(warnings, "Claude Code and OpenCode were not looked for: "+err.Error())
	}
	projects := project.NewManager(appData, operations.IsActive)
	approvals := goals.NewApprovals(appData, projects)
	builds := build.New(appData, projects, approvals, config.Choose, agent.New)
	deploys := deploy.New(appData, projects, approvals, builds, config.Choose, agent.New)
	app.RegisterService(application.NewService(desktop.NewService(desktop.Core{
		Projects:   projects,
		Settings:   config,
		Chats:      spec.NewChats(appData, projects, config.Choose, agent.New),
		Questions:  spec.NewQuestions(appData, projects, config.Choose, agent.New, builds.Report, deploys.Report),
		Approvals:  approvals,
		Builds:     builds,
		Deploys:    deploys,
		Publishes:  publish.New(appData, projects, approvals, builds, config),
		Operations: operations,
		Overview:   overview.New(projects, approvals, builds, deploys, operations),
	}, quit, warnings)))

	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Umbra Factory",
		Width:     1280,
		Height:    820,
		MinWidth:  900,
		MinHeight: 600,
		Mac: application.MacWindow{
			Appearance: application.NSAppearanceNameDarkAqua,
		},
		BackgroundColour: application.NewRGB(26, 26, 22),
		URL:              "/",
	})
	// Closing the only window quits the app. Quit first, so that the window stays when the user cancels.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		app.Quit()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
