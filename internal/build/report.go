package build

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"umbra-factory/internal/check"
)

const (
	reportBuilds = 10
	// reportOutput limits one output, and reportBytes all of them together. The newest come first.
	reportOutput = 20_000
	reportBytes  = 100_000
)

// Report describes the builds of a project for an agent, with every check result of the latest one.
func (b *Builder) Report(id string) (string, error) {
	records, err := b.List(id)
	if err != nil {
		return "", err
	}
	if len(records) == 0 {
		return "# Builds\n\nThere are no builds yet, so there are no check results.", nil
	}
	// The agent cannot be asked during a build, so a build that still says so has ended without saving it.
	for i := range records {
		if records[i].State == Running {
			records[i].State = Interrupted
		}
	}
	var text strings.Builder
	text.WriteString("# Builds\n\nNewest first:\n\n")
	for _, record := range records[:min(len(records), reportBuilds)] {
		fmt.Fprintf(&text, "- %s: %s after %d of at most %d attempts, on branch %s", record.ID, record.State, len(record.Attempts), record.MaxAttempts, record.Branch)
		if record.Reason != "" {
			fmt.Fprintf(&text, " (%s)", record.Reason)
		}
		text.WriteString("\n")
	}
	if hidden := len(records) - reportBuilds; hidden > 0 {
		fmt.Fprintf(&text, "- and %d older\n", hidden)
	}

	latest := records[0]
	fmt.Fprintf(&text, "\n# Checks of the latest build, %s\n\nThe complete outputs are in %s, as <attempt>-<goal>.txt.\n",
		latest.ID, b.store.Path(filepath.Join(folder(id), latest.ID, "checks")))
	budget := reportBytes
	for i := len(latest.Attempts) - 1; i >= 0; i-- {
		attempt := latest.Attempts[i]
		fmt.Fprintf(&text, "\n## Attempt %d\n\nAgent: %s.", attempt.Number, attempt.Agent)
		if attempt.Commit != "" {
			fmt.Fprintf(&text, " Commit: %s.", attempt.Commit)
		}
		if attempt.Summary != "" {
			fmt.Fprintf(&text, " It said:\n\n<output>\n%s\n</output>", lastLines(attempt.Summary, reportOutput))
		}
		text.WriteString("\n")
		if err := b.reportChecks(&text, id, latest, attempt.Number, attempt.Checks, &budget); err != nil {
			return "", err
		}
	}
	text.WriteString("\n## Before the first attempt\n")
	if err := b.reportChecks(&text, id, latest, 0, latest.Baseline, &budget); err != nil {
		return "", err
	}
	return text.String(), nil
}

func (b *Builder) reportChecks(text *strings.Builder, id string, record Record, attempt int, results []check.Result, budget *int) error {
	byGoal := map[string]check.Result{}
	for _, result := range results {
		byGoal[result.Goal] = result
	}
	newest := attempt == len(record.Attempts)
	for _, goal := range record.Goals {
		result, checked := byGoal[goal.ID]
		how := "not checked"
		switch {
		case !checked:
		case result.Passed:
			how = "passed"
		case result.TimedOut:
			how = fmt.Sprintf("failed, did not end within %s", goal.Timeout())
		default:
			how = fmt.Sprintf("failed with exit code %d", result.ExitCode)
		}
		fmt.Fprintf(text, "\n- %s (%s): %s", goal.ID, goal.Title, how)
		if !checked {
			continue
		}
		fmt.Fprintf(text, " after %gs. Check: `%s`", result.Seconds, goal.Check)
		// What a goal printed when it passed matters only for how things are now.
		if result.Passed && !newest {
			continue
		}
		output, err := b.CheckOutput(id, record.ID, attempt, goal.ID)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if output = lastLines(output, min(reportOutput, *budget)); output == "" {
			continue
		}
		*budget -= len(output)
		fmt.Fprintf(text, "\n\n<output>\n%s\n</output>\n", output)
	}
	text.WriteString("\n")
	return nil
}
