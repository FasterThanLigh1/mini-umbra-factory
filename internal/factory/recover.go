package factory

import (
	"encoding/json"
	"errors"
	"path/filepath"

	"umbra-factory/internal/store"
)

// States that build and deploy records have in common.
const (
	StateRunning     = "running"
	StateInterrupted = "interrupted"
)

// Recover marks builds and deploys that were running when the app ended unexpectedly. Call it once at
// launch, before anything starts. A record that cannot be read does not stop the others.
func Recover(s *store.Store) error {
	var problems []error
	for _, pattern := range []string{"projects/*/builds/*/build.json", "projects/*/deploys/*/deploy.json"} {
		paths, err := filepath.Glob(s.Path(pattern))
		if err != nil {
			return err
		}
		for _, path := range paths {
			name, err := filepath.Rel(s.Path(""), path)
			if err == nil {
				err = interrupt(s, name)
			}
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func interrupt(s *store.Store, name string) error {
	// The raw fields keep everything else in the record as it is.
	var record map[string]json.RawMessage
	if err := s.ReadJSON(name, &record); err != nil {
		return err
	}
	if string(record["state"]) != `"`+StateRunning+`"` {
		return nil
	}
	record["state"] = json.RawMessage(`"` + StateInterrupted + `"`)
	return s.WriteJSON(name, record)
}
