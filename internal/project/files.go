package project

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"umbra-factory/internal/store"
)

// Folder holds the step files inside a project.
const Folder = ".factory"

const (
	PlanFile   = "plan.md"
	BuildFile  = "build.md"
	DeployFile = "deploy.md"
	SpecFile   = "spec.md"
	GoalsFile  = "goals.json"
)

var (
	stepFiles     = []string{PlanFile, BuildFile, DeployFile}
	editableFiles = append(slices.Clone(stepFiles), SpecFile, GoalsFile)
)

//go:embed defaults/*.md
var defaults embed.FS

// File is one editable file. Hash identifies the content on disk and is empty when there is no file.
type File struct {
	Name   string `json:"name"`
	Text   string `json:"text"`
	Hash   string `json:"hash"`
	Exists bool   `json:"exists"`
}

// SaveResult holds the content now on disk. When Saved is false, that is a change made elsewhere.
type SaveResult struct {
	Saved bool `json:"saved"`
	File  File `json:"file"`
}

func (m *Manager) ReadFile(id, name string) (File, error) {
	path, err := m.filePath(id, name)
	if err != nil {
		return File{}, err
	}
	return readFile(path)
}

// SaveFile writes only if the file still has the content identified by baseHash.
func (m *Manager) SaveFile(id, name, text, baseHash string) (SaveResult, error) {
	path, err := m.filePath(id, name)
	if err != nil {
		return SaveResult{}, err
	}
	current, err := readFile(path)
	if err != nil {
		return SaveResult{}, err
	}
	if current.Hash != baseHash {
		return SaveResult{File: current}, nil
	}

	perm := fs.FileMode(0o644)
	if current.Exists {
		// Replacing the file must not replace a symbolic link or lose the user's permissions.
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return SaveResult{}, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return SaveResult{}, err
		}
		perm = info.Mode().Perm()
	} else if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return SaveResult{}, err
	}
	if err := store.WriteAtomic(path, []byte(text), perm); err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Saved: true, File: newFile(name, []byte(text))}, nil
}

func (m *Manager) filePath(id, name string) (string, error) {
	if !slices.Contains(editableFiles, name) {
		return "", fmt.Errorf("%q is not a step file", name)
	}
	p, err := m.Get(id)
	if err != nil {
		return "", err
	}
	if p.Missing {
		return "", fmt.Errorf("the project folder %s is missing", p.Path)
	}
	return filepath.Join(p.Path, Folder, name), nil
}

func readFile(path string) (File, error) {
	name := filepath.Base(path)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return File{Name: name}, nil
	}
	if err != nil {
		return File{}, err
	}
	if !utf8.Valid(data) {
		return File{}, fmt.Errorf("%s is not a UTF-8 text file", name)
	}
	return newFile(name, data), nil
}

func newFile(name string, data []byte) File {
	sum := sha256.Sum256(data)
	return File{Name: name, Text: string(data), Hash: hex.EncodeToString(sum[:]), Exists: true}
}

// writeDefaults creates the step files that do not exist yet.
func writeDefaults(dir string) error {
	folder := filepath.Join(dir, Folder)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	for _, name := range stepFiles {
		data, err := defaults.ReadFile("defaults/" + name)
		if err != nil {
			return err
		}
		if err := createFile(filepath.Join(folder, name), data); err != nil {
			return err
		}
	}
	return nil
}

func createFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Close())
}
