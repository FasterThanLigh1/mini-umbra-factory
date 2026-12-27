// Package goals reads the goals of a project and keeps what the user approved.
package goals

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	version        = 1
	defaultTimeout = 5 * time.Minute
	maxTimeout     = 24 * time.Hour
)

// Format explains goals.json to an agent.
const Format = "```json\n" + `{
  "version": 1,
  "goals": [
    { "id": "tests", "title": "All tests pass", "check": "npm test", "timeoutSeconds": 300 }
  ]
}` + "\n```\n\n" + `- "id": unique, up to 64 letters, digits, dots, dashes and underscores, starting with a letter or digit.
- "title": what is true when the goal is met.
- "check": a command for /bin/sh, run from the project root without a terminal. Exit code 0 means that the goal is met.
- "timeoutSeconds": optional, 300 when left out.
- No other fields are allowed.`

// Goal is met when its check command exits with code zero in time.
type Goal struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Check string `json:"check"`
	// TimeoutSeconds is five minutes when zero.
	TimeoutSeconds int `json:"timeoutSeconds,omitempty"`
}

func (g Goal) Timeout() time.Duration {
	if g.TimeoutSeconds == 0 {
		return defaultTimeout
	}
	return time.Duration(g.TimeoutSeconds) * time.Second
}

// Ids become file names, so they are limited to characters that are safe there.
var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Parse reads goals.json. The error names every problem, one per line.
func Parse(data []byte) ([]Goal, error) {
	var file struct {
		Version int    `json:"version"`
		Goals   []Goal `json:"goals"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	// A misspelled field would otherwise be ignored without a word, such as "timeout".
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("goals.json cannot be read: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("goals.json has more text after the goals")
	}

	var problems []error
	report := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	if file.Version != version {
		report("goals.json needs \"version\": %d", version)
	}
	if len(file.Goals) == 0 {
		report("there must be at least one goal")
	}
	seen := map[string]bool{}
	for i, goal := range file.Goals {
		name := fmt.Sprintf("goal %d", i+1)
		if goal.ID != "" {
			name = fmt.Sprintf("goal %q", goal.ID)
		}
		// File names on macOS do not tell upper from lower case.
		key := strings.ToLower(goal.ID)
		switch {
		case goal.ID == "":
			report("%s has no id", name)
		case !validID.MatchString(goal.ID):
			report("%s: the id may have up to 64 letters, digits, dots, dashes and underscores, and starts with a letter or digit", name)
		case seen[key]:
			report("%s: the id is used more than once", name)
		}
		seen[key] = true
		if strings.TrimSpace(goal.Title) == "" {
			report("%s has no title", name)
		}
		if strings.TrimSpace(goal.Check) == "" {
			report("%s has no check command", name)
		}
		if goal.TimeoutSeconds < 0 || goal.TimeoutSeconds > int(maxTimeout/time.Second) {
			report("%s: timeoutSeconds must be between 1 and %d", name, int(maxTimeout/time.Second))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	return file.Goals, nil
}
