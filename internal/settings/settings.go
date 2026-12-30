// Package settings stores how to run the coding CLIs, and reads the user's shell environment.
package settings

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/git"
	"umbra-factory/internal/store"
)

const (
	defaultBranch   = "main"
	defaultAttempts = 5
	maxAttempts     = 100
	defaultMinutes  = 30
	maxMinutes      = 24 * 60
)

// Settings apply to every project.
type Settings struct {
	// CLI is used by projects that do not choose one.
	CLI      agent.CLI    `json:"cli"`
	Claude   agent.Config `json:"claude"`
	OpenCode agent.Config `json:"opencode"`
}

// For returns how to run one CLI.
func (s Settings) For(cli agent.CLI) agent.Config {
	if cli == agent.OpenCode {
		return s.OpenCode
	}
	return s.Claude
}

func (s Settings) validate() error {
	if !known(s.CLI) {
		return fmt.Errorf("unknown CLI %q", s.CLI)
	}
	return errors.Join(s.Claude.Validate(agent.Claude), s.OpenCode.Validate(agent.OpenCode))
}

// Project holds the choices for one project.
type Project struct {
	// CLI is the default one when empty.
	CLI            agent.CLI `json:"cli"`
	MaxAttempts    int       `json:"maxAttempts"`
	TimeoutMinutes int       `json:"timeoutMinutes"`
	// MainBranch is where finished work ends up on the remote.
	MainBranch string `json:"mainBranch"`
	// PushBranch gets the work of a passed build. Nothing can be pushed while it is empty.
	PushBranch string `json:"pushBranch"`
}

func (p Project) validate() error {
	if p.CLI != "" && !known(p.CLI) {
		return fmt.Errorf("unknown CLI %q", p.CLI)
	}
	if p.MaxAttempts < 1 || p.MaxAttempts > maxAttempts {
		return fmt.Errorf("the number of attempts must be between 1 and %d", maxAttempts)
	}
	if p.TimeoutMinutes < 1 || p.TimeoutMinutes > maxMinutes {
		return fmt.Errorf("the time limit must be between 1 and %d minutes", maxMinutes)
	}
	if p.MainBranch == "" {
		return errors.New("the main branch must have a name")
	}
	if err := git.CheckBranchName(context.Background(), p.MainBranch); err != nil {
		return err
	}
	if p.PushBranch == "" {
		return nil
	}
	return git.CheckBranchName(context.Background(), p.PushBranch)
}

func known(cli agent.CLI) bool {
	return cli == agent.Claude || cli == agent.OpenCode
}

const settingsFile = "settings.json"

func projectFile(id string) string {
	return filepath.Join("projects", id, "settings.json")
}

// Manager reads and writes the settings files. It is safe for concurrent use.
type Manager struct {
	store *store.Store
	mu    sync.Mutex
}

func NewManager(s *store.Store) *Manager {
	return &Manager{store: s}
}

func (m *Manager) Load() (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.load()
}

func (m *Manager) load() (Settings, error) {
	s := Settings{
		CLI:      agent.Claude,
		Claude:   agent.Config{Permission: agent.Automatic},
		OpenCode: agent.Config{Permission: agent.Automatic},
	}
	if err := m.store.ReadJSON(settingsFile, &s); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Settings{}, err
	}
	return s, nil
}

func (m *Manager) Save(s Settings) error {
	if err := s.validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.store.WriteJSON(settingsFile, s)
}

// Detect looks for CLIs that have no path yet and stores what it finds.
func (m *Manager) Detect() (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.load()
	if err != nil {
		return Settings{}, err
	}
	changed := false
	for cli, config := range map[agent.CLI]*agent.Config{agent.Claude: &s.Claude, agent.OpenCode: &s.OpenCode} {
		if config.Path != "" {
			continue
		}
		if config.Path, err = agent.Find(cli); err != nil {
			return Settings{}, fmt.Errorf("look for %s: %w", cli.Title(), err)
		}
		changed = changed || config.Path != ""
	}
	if !changed {
		return s, nil
	}
	return s, m.store.WriteJSON(settingsFile, s)
}

func (m *Manager) LoadProject(id string) (Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := Project{MaxAttempts: defaultAttempts, TimeoutMinutes: defaultMinutes, MainBranch: defaultBranch}
	if err := m.store.ReadJSON(projectFile(id), &p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Project{}, err
	}
	return p, nil
}

func (m *Manager) SaveProject(id string, p Project) error {
	if err := p.validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.store.WriteJSON(projectFile(id), p)
}

// Choice is the CLI that a project uses, with its limits.
type Choice struct {
	CLI    agent.CLI
	Config agent.Config
	Limits Project
}

// Choose returns the CLI for a project, or an error for the user when it does not work.
func (m *Manager) Choose(ctx context.Context, id string) (Choice, error) {
	limits, err := m.LoadProject(id)
	if err != nil {
		return Choice{}, err
	}
	all, err := m.Load()
	if err != nil {
		return Choice{}, err
	}
	cli := limits.CLI
	if cli == "" {
		cli = all.CLI
	}
	config := all.For(cli)
	if config.Path == "" {
		return Choice{}, fmt.Errorf("%s was not found. Set its path in Settings", cli.Title())
	}
	if _, err := agent.Version(ctx, config.Path); err != nil {
		return Choice{}, fmt.Errorf("%s does not work. Check its path in Settings: %w", cli.Title(), err)
	}
	return Choice{CLI: cli, Config: config, Limits: limits}, nil
}
