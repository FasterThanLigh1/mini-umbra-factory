// Package project manages the list of project folders and their step files.
package project

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"umbra-factory/internal/git"
	"umbra-factory/internal/store"
)

const listFile = "projects.json"

type Project struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Missing bool   `json:"missing"`
}

// record is the part of a project that is saved.
type record struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

func (r record) project() Project {
	return Project{ID: r.ID, Name: r.Name, Path: r.Path, Missing: !isDir(r.Path)}
}

// Need is something the user must confirm before a folder can be added.
type Need string

const (
	NeedNothing     Need = ""
	NeedRepository  Need = "repository"
	NeedFirstCommit Need = "first-commit"
)

// AddResult holds the project, or what the user must confirm first.
type AddResult struct {
	Project       *Project `json:"project"`
	Need          Need     `json:"need"`
	AlreadyListed bool     `json:"alreadyListed"`
}

type Manager struct {
	store    *store.Store
	isActive func(id string) bool
	// changing makes read-change-write of the list one step. Reading alone needs no lock,
	// because the file is always replaced as a whole.
	changing sync.Mutex
}

// NewManager uses isActive to refuse removing a project with an operation in progress.
func NewManager(s *store.Store, isActive func(id string) bool) *Manager {
	return &Manager{store: s, isActive: isActive}
}

func (m *Manager) List() ([]Project, error) {
	records, err := m.load()
	if err != nil {
		return nil, err
	}
	projects := make([]Project, 0, len(records))
	for _, r := range records {
		projects = append(projects, r.project())
	}
	return projects, nil
}

func (m *Manager) Get(id string) (Project, error) {
	records, err := m.load()
	if err != nil {
		return Project{}, err
	}
	for _, r := range records {
		if r.ID == id {
			return r.project(), nil
		}
	}
	return Project{}, errors.New("this project is not in the list")
}

// Create makes a new folder with a Git repository and one commit, and lists it.
func (m *Manager) Create(ctx context.Context, parent, name string) (Project, error) {
	name = strings.TrimSpace(name)
	if err := checkName(name); err != nil {
		return Project{}, err
	}
	parent, err := canonical(parent)
	if err != nil {
		return Project{}, err
	}
	m.changing.Lock()
	defer m.changing.Unlock()

	dir := filepath.Join(parent, name)
	created, err := makeEmptyDir(dir)
	if err != nil {
		return Project{}, err
	}
	if err := startRepository(ctx, dir, true); err != nil {
		if created {
			err = errors.Join(err, os.Remove(dir))
		}
		return Project{}, err
	}
	return m.register(dir)
}

// Add lists an existing folder. It changes nothing when the result has a Need;
// call it again with confirmed set after the user agrees.
func (m *Manager) Add(ctx context.Context, path string, confirmed bool) (AddResult, error) {
	dir, err := canonical(path)
	if err != nil {
		return AddResult{}, err
	}
	m.changing.Lock()
	defer m.changing.Unlock()

	records, err := m.load()
	if err != nil {
		return AddResult{}, err
	}
	for _, r := range records {
		if sameFolder(r.Path, dir) {
			p := r.project()
			return AddResult{Project: &p, AlreadyListed: true}, nil
		}
	}

	need, err := inspect(ctx, dir)
	if err != nil {
		return AddResult{}, err
	}
	if need != NeedNothing {
		if !confirmed {
			return AddResult{Need: need}, nil
		}
		if err := startRepository(ctx, dir, need == NeedRepository); err != nil {
			return AddResult{}, err
		}
	} else if err := git.ExcludeLocally(ctx, dir, Folder); err != nil {
		return AddResult{}, err
	}

	p, err := m.register(dir)
	if err != nil {
		return AddResult{}, err
	}
	return AddResult{Project: &p}, nil
}

// Remove takes a project out of the list and leaves its folder alone.
func (m *Manager) Remove(id string) error {
	m.changing.Lock()
	defer m.changing.Unlock()

	if m.isActive(id) {
		return errors.New("this project is busy. Stop it before removing it")
	}
	records, err := m.load()
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(records, func(r record) bool { return r.ID == id })
	return m.store.WriteJSON(listFile, kept)
}

func (m *Manager) load() ([]record, error) {
	var records []record
	err := m.store.ReadJSON(listFile, &records)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return records, nil
}

// register writes missing step files and saves the folder in the list.
func (m *Manager) register(dir string) (Project, error) {
	if err := writeDefaults(dir); err != nil {
		return Project{}, err
	}
	records, err := m.load()
	if err != nil {
		return Project{}, err
	}
	added := record{ID: idFor(dir), Name: filepath.Base(dir), Path: dir}
	// A listed folder that was deleted and is now created again keeps its entry.
	if !slices.ContainsFunc(records, func(r record) bool { return r.ID == added.ID }) {
		if err := m.store.WriteJSON(listFile, append(records, added)); err != nil {
			return Project{}, err
		}
	}
	return added.project(), nil
}

// inspect reports what a folder lacks before it can be a project.
func inspect(ctx context.Context, dir string) (Need, error) {
	root, err := git.Root(ctx, dir)
	if errors.Is(err, git.ErrNoRepository) {
		return NeedRepository, nil
	}
	if err != nil {
		return NeedNothing, err
	}
	if !sameFolder(root, dir) {
		return NeedNothing, fmt.Errorf("this folder is inside another Git repository. Add %s instead", root)
	}
	has, err := git.HasCommits(ctx, dir)
	if err != nil {
		return NeedNothing, err
	}
	if !has {
		return NeedFirstCommit, nil
	}
	return NeedNothing, nil
}

// startRepository makes the first commit, after creating the repository if asked.
// A repository it created is removed again when the commit fails, so the user can retry.
func startRepository(ctx context.Context, dir string, create bool) (err error) {
	if create {
		defer func() {
			if err != nil {
				err = errors.Join(err, os.RemoveAll(filepath.Join(dir, ".git")))
			}
		}()
		if err := git.Init(ctx, dir); err != nil {
			return err
		}
	}
	if err := git.ExcludeLocally(ctx, dir, Folder); err != nil {
		return err
	}
	return git.FirstCommit(ctx, dir)
}

func checkName(name string) error {
	switch {
	case name == "":
		return errors.New("enter a project name")
	case strings.HasPrefix(name, "."):
		return errors.New("a project name cannot start with a dot")
	case strings.ContainsAny(name, "/:\x00"):
		return errors.New("a project name cannot contain / or :")
	}
	return nil
}

// makeEmptyDir reports whether it created the folder. An empty folder that already exists is fine.
func makeEmptyDir(dir string) (bool, error) {
	err := os.Mkdir(dir, 0o755)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	if len(entries) > 0 {
		return false, fmt.Errorf("%s already exists and is not empty. Add it as an existing project instead", dir)
	}
	return false, nil
}

// canonical resolves symbolic links, so that one folder has one path.
func canonical(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("choose a folder")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if !isDir(resolved) {
		return "", fmt.Errorf("%s is not a folder", path)
	}
	return resolved, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// sameFolder also matches paths that differ only in case on a case-insensitive disk.
func sameFolder(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// idFor depends only on the path, so a project that is removed and added again finds its history.
func idFor(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(sum[:8])
}
