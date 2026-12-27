package build

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"umbra-factory/internal/check"
)

const (
	promptLines = 200
	// promptBytes is shared by all failed checks. OpenCode gets the prompt as an argument, which macOS
	// limits to 1 MB together with the environment.
	promptBytes = 200_000
)

// prompt tells the agent everything it needs, because each attempt starts with an empty conversation.
func (b *Build) prompt(number int, results []check.Result) (string, error) {
	var text strings.Builder
	fmt.Fprintf(&text, "%s\n\n", strings.TrimSpace(b.instructions))
	fmt.Fprintf(&text, "# This attempt\n\nThis is attempt %d of %d. ", number, b.record.MaxAttempts)
	text.WriteString("The factory runs the checks itself after you finish and commits your work. " +
		"Do not commit, push, merge or switch branches, and do not change the goals. Nobody can answer questions.\n\n")
	fmt.Fprintf(&text, "# Approved spec\n\n%s\n\n", strings.TrimSpace(b.contract.Spec))
	fmt.Fprintf(&text, "# Approved goals\n\n%s\n\n", strings.TrimSpace(b.contract.GoalsText))
	text.WriteString("# Goals that fail now\n")

	budget := promptBytes / max(len(results)-passed(results), 1)
	for i, result := range results {
		if result.Passed {
			continue
		}
		output, err := b.CheckOutput(b.project.ID, b.record.ID, number-1, result.Goal)
		if err != nil {
			return "", err
		}
		goal := b.contract.Goals[i]
		how := fmt.Sprintf("ended with exit code %d", result.ExitCode)
		if result.TimedOut {
			how = fmt.Sprintf("did not end within %s", goal.Timeout())
		}
		fmt.Fprintf(&text, "\n## %s: %s\n\nThe check `%s` %s. ", goal.ID, goal.Title, goal.Check, how)
		if output = lastLines(output, budget); output == "" {
			text.WriteString("It printed nothing.\n")
		} else {
			fmt.Fprintf(&text, "The end of its output:\n\n<output>\n%s\n</output>\n", output)
		}
	}
	return text.String(), nil
}

func lastLines(text string, maxBytes int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	text = strings.Join(lines[max(len(lines)-promptLines, 0):], "\n")
	if len(text) <= maxBytes {
		return text
	}
	text = text[len(text)-maxBytes:]
	for text != "" && !utf8.RuneStart(text[0]) {
		text = text[1:]
	}
	return text
}
