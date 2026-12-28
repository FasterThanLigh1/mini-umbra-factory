package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

func openCodeArgs(config Config, req Request) []string {
	// Without --standalone, commands run in a shared server that Stop cannot reach.
	args := []string{"run", "--format", "json", "--standalone", "--archived"}
	if req.Session != "" {
		args = append(args, "--session", req.Session)
	}
	if config.Model != "" {
		args = append(args, "--model", config.Model)
	}
	if req.limited() {
		args = append(args, "--agent", limitedAgent)
	}
	// This approves only what the rules of the agent do not deny.
	if config.Permission == Automatic {
		args = append(args, "--auto")
	}
	return append(args, "--", req.Prompt)
}

// limitedAgent is defined by openCodeLimits.
const limitedAgent = "umbra-factory-limited"

// openCodeLimits returns the environment variable that defines an agent that edits only the folder, or
// nothing when it is empty.
// OpenCode does not document this variable, and only reads it with --standalone.
func openCodeLimits(folder string) (string, error) {
	type rule struct {
		Action   string `json:"action"`
		Resource string `json:"resource"`
		Effect   string `json:"effect"`
	}
	// The last rule that matches wins.
	rules := []rule{{"edit", "*", "deny"}}
	description := "Edits nothing"
	if folder != "" {
		rules = append(rules, rule{"edit", folder + "/*", "allow"})
		description = "Edits only " + folder
	}
	// A subagent would work with its own rules.
	rules = append(rules, rule{"subagent", "*", "deny"})
	config, err := json.Marshal(map[string]any{"agents": map[string]any{limitedAgent: map[string]any{
		"description": description,
		"mode":        "primary",
		"permissions": rules,
	}}})
	return "OPENCODE_CONFIG_CONTENT=" + string(config), err
}

type openCodeLine struct {
	Type      string `json:"type"`
	SessionID string `json:"sessionID"`
	Attempt   int    `json:"attempt"`
	Error     struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
	Part struct {
		Text   string  `json:"text"`
		Tool   string  `json:"tool"`
		Reason string  `json:"reason"`
		Cost   float64 `json:"cost"`
		State  struct {
			Status string          `json:"status"`
			Input  json.RawMessage `json:"input"`
			Error  json.RawMessage `json:"error"`
		} `json:"state"`
	} `json:"part"`
}

type openCodeParser struct {
	session  string
	text     string
	cost     float64
	finished bool
	failed   *Failure
}

func (p *openCodeParser) line(data []byte) ([]Event, bool) {
	var line openCodeLine
	if json.Unmarshal(data, &line) != nil {
		return nil, false
	}
	if line.SessionID != "" {
		p.session = line.SessionID
	}
	switch line.Type {
	case "step_start":
		p.finished = false
		return nil, true
	case "step_finish":
		p.finished = true
		p.cost += line.Part.Cost
		return nil, true
	case "text":
		p.text = line.Part.Text
		return []Event{{Kind: Text, Text: p.text}}, true
	case "tool_use":
		events := []Event{{Kind: Tool, Tool: line.Part.Tool, Text: toolText(line.Part.State.Input)}}
		var problem string
		if json.Unmarshal(line.Part.State.Error, &problem) == nil && isOpenCodeDenial(problem) {
			events = append(events, Event{Kind: Denied, Tool: line.Part.Tool, Text: problem})
		}
		return events, true
	case "retry":
		return []Event{{Kind: Problem, Text: fmt.Sprintf("%s (attempt %d follows)", line.Error.Message, line.Attempt)}}, true
	case "error":
		p.failed = &Failure{Message: line.Error.Message, Login: line.Error.Type == "provider.auth"}
		return []Event{{Kind: Problem, Text: line.Error.Message}}, true
	}
	return nil, false
}

// isOpenCodeDenial knows a denial by its text, because the output has no separate field for it.
func isOpenCodeDenial(problem string) bool {
	return strings.HasPrefix(problem, "Permission denied") ||
		strings.Contains(problem, "cannot ask the user for permission")
}

func (p *openCodeParser) result() Result {
	return Result{Session: p.session, Text: p.text, CostUSD: p.cost}
}

func (p *openCodeParser) failure() *Failure {
	if p.failed != nil {
		return p.failed
	}
	if !p.finished {
		return &Failure{}
	}
	return nil
}
