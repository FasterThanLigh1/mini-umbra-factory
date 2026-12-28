package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"umbra-factory/internal/agent"
	"umbra-factory/internal/factory"
)

type State string

const (
	Running State = factory.StateRunning
	// Finished means that the agent ended without an error. Nothing has verified the deploy.
	Finished State = "finished"
	Failed   State = "failed"
	Stopped  State = "stopped"
	// Interrupted means that the app ended during the deploy.
	Interrupted State = factory.StateInterrupted
)

// Record is kept about every deploy, next to its log and the instructions that were approved.
type Record struct {
	ID    string `json:"id"`
	State State  `json:"state"`
	// Reason explains a failure.
	Reason   string     `json:"reason"`
	Approved time.Time  `json:"approved"`
	Ended    *time.Time `json:"ended"`
	CLI      agent.CLI  `json:"cli"`
	Build    string     `json:"build"`
	// Branch is empty when the commit was checked out directly.
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	// Summary is the last thing the agent said.
	Summary string  `json:"summary"`
	CostUSD float64 `json:"costUsd"`
}

// LogEntry is one line of the log.
type LogEntry struct {
	Time time.Time `json:"time"`
	agent.Event
}

const (
	// Milliseconds keep apart two deploys that are approved within a second.
	idFormat         = "20060102-150405.000"
	recordFile       = "deploy.json"
	logFile          = "log.jsonl"
	instructionsFile = "deploy.md"
)

func folder(id string) string {
	return filepath.Join("projects", id, "deploys")
}

func (d *Deploy) file(name string) string {
	return filepath.Join(folder(d.project.ID), d.record.ID, name)
}

func (d *Deploy) save() error {
	return d.store.WriteJSON(d.file(recordFile), d.record)
}

// List returns the deploys of a project, newest first.
func (d *Deployer) List(id string) ([]Record, error) {
	entries, err := os.ReadDir(d.store.Path(folder(id)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	records := []Record{}
	for _, entry := range slices.Backward(entries) {
		if !entry.IsDir() {
			continue
		}
		var record Record
		err := d.store.ReadJSON(filepath.Join(folder(id), entry.Name(), recordFile), &record)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			// One broken record must not hide the others.
			record = Record{ID: entry.Name(), State: Failed, Reason: "This record cannot be read: " + err.Error()}
		}
		records = append(records, record)
	}
	return records, nil
}

// path returns a file of a deploy. The id comes from the frontend, so it may not lead anywhere else.
func path(id, deploy, name string) (string, error) {
	if _, err := time.Parse(idFormat, deploy); err != nil {
		return "", fmt.Errorf("%q is not a deploy", deploy)
	}
	return filepath.Join(folder(id), deploy, name), nil
}

// Log returns the entries of a deploy's log after the first skip entries.
func (d *Deployer) Log(id, deploy string, skip int) ([]LogEntry, error) {
	name, err := path(id, deploy, logFile)
	if err != nil {
		return nil, err
	}
	lines, err := d.store.ReadLog(name)
	if err != nil {
		return nil, err
	}
	entries := []LogEntry{}
	for _, line := range lines[min(max(skip, 0), len(lines)):] {
		var entry LogEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Instructions returns the text that the user approved for a deploy.
func (d *Deployer) Instructions(id, deploy string) (string, error) {
	name, err := path(id, deploy, instructionsFile)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(d.store.Path(name))
	return string(data), err
}

// Report describes the latest deploy of a project for an agent.
func (d *Deployer) Report(id string) (string, error) {
	records, err := d.List(id)
	if err != nil {
		return "", err
	}
	if len(records) == 0 {
		return "# Deploys\n\nNothing was deployed yet.", nil
	}
	latest := records[0]
	text := fmt.Sprintf("# Latest deploy\n\n%s: %s, from build %s at commit %s. The app does not verify deploys.", latest.ID, latest.State, latest.Build, latest.Commit)
	if latest.Reason != "" {
		text += "\n\nReason: " + latest.Reason
	}
	if latest.Summary != "" {
		text += "\n\nThe agent said:\n\n<output>\n" + latest.Summary + "\n</output>"
	}
	return text, nil
}
