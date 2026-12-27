package agent

import (
	"encoding/json"
	"strings"
)

func claudeArgs(config Config, req Request) []string {
	args := []string{"-p", "--output-format", "stream-json", "--verbose"}
	if req.Session != "" {
		args = append(args, "--resume", req.Session)
	}
	if config.Model != "" {
		args = append(args, "--model", config.Model)
	}
	if req.EditOnly != "" {
		// An Edit rule covers every tool that writes files, and dontAsk denies what no rule allows.
		return append(args, "--allowedTools", "Edit("+req.EditOnly+"/**)", "--permission-mode", "dontAsk", "--permission-prompts", "none")
	}
	switch config.Permission {
	case Bypass:
		return append(args, "--permission-mode", "bypassPermissions")
	case Allowlist:
		if len(config.AllowedTools) > 0 {
			args = append(append(args, "--allowedTools"), config.AllowedTools...)
		}
		// These flags also end the list of tools, which has no fixed length.
		return append(args, "--permission-mode", "acceptEdits", "--permission-prompts", "none")
	default:
		return append(args, "--permission-mode", "auto", "--permission-prompts", "none")
	}
}

type claudeLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
	// Error is set on assistant messages that stand for a failed request.
	Error string `json:"error"`
	// Message is an object on assistant lines and plain text on denials.
	Message json.RawMessage `json:"message"`
}

type claudeMessage struct {
	Content []claudeContent `json:"content"`
}

type claudeContent struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type claudeDenial struct {
	Tool    string `json:"tool_name"`
	Message string `json:"message"`
}

type claudeResult struct {
	IsError bool     `json:"is_error"`
	Result  string   `json:"result"`
	Errors  []string `json:"errors"`
	Cost    float64  `json:"total_cost_usd"`
}

type claudeParser struct {
	session string
	login   bool
	// last is the newest result, as background work can lead to more than one.
	last *claudeResult
}

func (p *claudeParser) line(data []byte) ([]Event, bool) {
	var line claudeLine
	if json.Unmarshal(data, &line) != nil {
		return nil, false
	}
	switch line.Type {
	case "system":
		return p.system(line, data)
	case "assistant":
		if line.Error == "authentication_failed" {
			p.login = true
		}
		var message claudeMessage
		if json.Unmarshal(line.Message, &message) != nil {
			return nil, false
		}
		kind := Text
		if line.Error != "" {
			kind = Problem
		}
		var events []Event
		for _, part := range message.Content {
			switch part.Type {
			case "text":
				events = append(events, Event{Kind: kind, Text: part.Text})
			case "tool_use":
				events = append(events, Event{Kind: Tool, Tool: part.Name, Text: toolText(part.Input)})
			}
		}
		return events, true
	case "result":
		var result claudeResult
		if json.Unmarshal(data, &result) != nil {
			return nil, false
		}
		p.last = &result
		p.session = line.SessionID
		return nil, true
	case "user", "rate_limit_event":
		return nil, true
	}
	return nil, false
}

func (p *claudeParser) system(line claudeLine, data []byte) ([]Event, bool) {
	switch line.Subtype {
	case "init":
		p.session = line.SessionID
		return nil, true
	case "permission_denied":
		var denial claudeDenial
		if json.Unmarshal(data, &denial) != nil {
			return nil, false
		}
		return []Event{{Kind: Denied, Tool: denial.Tool, Text: denial.Message}}, true
	case "hook_started", "hook_response", "thinking_tokens":
		return nil, true
	}
	return nil, false
}

func (p *claudeParser) result() Result {
	r := Result{Session: p.session}
	if p.last != nil {
		r.Text, r.CostUSD = p.last.Result, p.last.Cost
	}
	return r
}

func (p *claudeParser) failure() *Failure {
	if p.last != nil && !p.last.IsError {
		return nil
	}
	failure := &Failure{Login: p.login}
	if p.last != nil {
		failure.Message = p.last.Result
		if failure.Message == "" {
			failure.Message = strings.Join(p.last.Errors, "; ")
		}
	}
	return failure
}

// toolText picks the part of a tool's input that says most about what it does.
func toolText(input json.RawMessage) string {
	var fields map[string]any
	if json.Unmarshal(input, &fields) == nil {
		for _, name := range []string{"command", "file_path", "path", "filePath", "pattern", "url", "query", "description"} {
			if text, ok := fields[name].(string); ok && text != "" {
				return text
			}
		}
	}
	return string(input)
}
