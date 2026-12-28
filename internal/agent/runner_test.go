package agent

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"umbra-factory/internal/proc"
)

const (
	claudeOutput   = "claude-2.1.358"
	openCodeOutput = "opencode-2.6.7"
)

func recorded(t *testing.T, folder, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", folder, name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return "replay " + path
}

func run(t *testing.T, cli CLI, steps ...string) ([]Event, Result, error) {
	t.Helper()
	config := Config{Path: fakePath(t, steps...), Permission: Automatic}
	var events []Event
	result, err := New(cli, config).Run(context.Background(), Request{Folder: t.TempDir(), Prompt: "hi"}, func(e Event) {
		events = append(events, e)
	})
	return events, result, err
}

func has(events []Event, kind EventKind, tool, text string) bool {
	return slices.ContainsFunc(events, func(e Event) bool {
		return e.Kind == kind && e.Tool == tool && strings.Contains(e.Text, text)
	})
}

func TestSuccess(t *testing.T) {
	for _, test := range []struct {
		cli          CLI
		folder, tool string
		session      string
	}{
		{Claude, claudeOutput, "Bash", "dcd2c4d6-2ee2-429d-901c-0205cdb01111"},
		{OpenCode, openCodeOutput, "shell", "ses_d4cc57ba5ffe5AERLRnRoP8Owk"},
	} {
		events, result, err := run(t, test.cli, recorded(t, test.folder, "success"))
		if err != nil {
			t.Errorf("%s: %v", test.cli, err)
		}
		if !has(events, Tool, test.tool, "cat hello.txt") || !has(events, Text, "", "hello.txt") {
			t.Errorf("%s: got events %+v", test.cli, events)
		}
		if slices.ContainsFunc(events, func(e Event) bool { return e.Kind == Raw }) {
			t.Errorf("%s: a known line was not recognized: %+v", test.cli, events)
		}
		if result.Session != test.session || !strings.Contains(result.Text, "hello") {
			t.Errorf("%s: got %+v", test.cli, result)
		}
		if test.cli == Claude && result.CostUSD == 0 {
			t.Error("the cost is missing")
		}
	}
}

func TestReportedErrors(t *testing.T) {
	for _, test := range []struct {
		cli                   CLI
		folder, name, message string
		login                 bool
	}{
		{Claude, claudeOutput, "error", "no-such-model", false},
		{Claude, claudeOutput, "nosession", "No conversation found", false},
		{Claude, claudeOutput, "nologin", "Not logged in", true},
		{OpenCode, openCodeOutput, "error", "Model unavailable", false},
		{OpenCode, openCodeOutput, "nologin", "Missing Authentication", true},
	} {
		// The fake CLI exits with code zero, so only the output tells that the run failed.
		_, _, err := run(t, test.cli, recorded(t, test.folder, test.name))
		if err == nil || !strings.Contains(err.Error(), test.message) {
			t.Errorf("%s %s: got %v, want %q", test.cli, test.name, err, test.message)
			continue
		}
		if IsLogin(err) != test.login || strings.Contains(err.Error(), "in a terminal") != test.login {
			t.Errorf("%s %s: got login %v in %q", test.cli, test.name, IsLogin(err), err)
		}
	}
}

func TestFailsWithoutReportedError(t *testing.T) {
	for _, cli := range []CLI{Claude, OpenCode} {
		folder := map[CLI]string{Claude: claudeOutput, OpenCode: openCodeOutput}[cli]
		var failure *Failure
		if _, _, err := run(t, cli, recorded(t, folder, "success"), "exit 3"); !errors.As(err, &failure) {
			t.Errorf("%s with exit code 3: got %v", cli, err)
		}
		if _, _, err := run(t, cli, "exit 0"); !errors.As(err, &failure) {
			t.Errorf("%s without output: got %v", cli, err)
		}
		if _, _, err := run(t, cli, "warn no space left", "exit 1"); err == nil || !strings.Contains(err.Error(), "no space left") {
			t.Errorf("%s: got %v, want the last warning", cli, err)
		}
	}
	if _, err := New(Claude, Config{Path: "/no/such/cli"}).Run(context.Background(), Request{}, func(Event) {}); err == nil {
		t.Error("a missing CLI gave no error")
	}
}

func TestDenial(t *testing.T) {
	for _, test := range []struct {
		cli                      CLI
		folder, name, tool, text string
	}{
		{Claude, claudeOutput, "denied", "Bash", "touch denied.txt"},
		{OpenCode, openCodeOutput, "denied", "shell", "Permission denied"},
		{OpenCode, openCodeOutput, "ask", "shell", "cannot ask the user"},
	} {
		events, _, err := run(t, test.cli, recorded(t, test.folder, test.name))
		if err != nil {
			t.Errorf("%s: %v", test.cli, err)
		}
		if !has(events, Tool, test.tool, "touch denied.txt") || !has(events, Denied, test.tool, test.text) {
			t.Errorf("%s: got %+v", test.cli, events)
		}
	}
}

func TestUnknownLinesAreKept(t *testing.T) {
	for _, cli := range []CLI{Claude, OpenCode} {
		folder := map[CLI]string{Claude: claudeOutput, OpenCode: openCodeOutput}[cli]
		long := strings.Repeat("x", 200_000)
		events, _, err := run(t, cli, "print not json", `print {"type":"news"}`, "print [1]", "print "+long, "warn \x1b[93m! \x1b[0mcareful", recorded(t, folder, "success"))
		if err != nil {
			t.Errorf("%s: %v", cli, err)
		}
		for _, text := range []string{"not json", `{"type":"news"}`, "[1]", long, "! careful"} {
			if !has(events, Raw, "", text) {
				t.Errorf("%s: %.30q is missing", cli, text)
			}
		}
	}
}

func TestStopAndTimeout(t *testing.T) {
	for _, cli := range []CLI{Claude, OpenCode} {
		runner := New(cli, Config{Path: fakePath(t, "print started", "hang"), Permission: Automatic})
		ctx, stop := context.WithCancel(context.Background())
		_, err := runner.Run(ctx, Request{Prompt: "hi"}, func(Event) { stop() })
		if !errors.Is(err, proc.ErrStopped) {
			t.Errorf("%s: got %v, want ErrStopped", cli, err)
		}
		_, err = runner.Run(context.Background(), Request{Prompt: "hi", Timeout: 100 * time.Millisecond}, func(Event) {})
		if !errors.Is(err, proc.ErrTimedOut) {
			t.Errorf("%s: got %v, want ErrTimedOut", cli, err)
		}
	}
}

func TestArguments(t *testing.T) {
	tools := []string{"Bash(npm test *)", "Edit"}
	for _, test := range []struct {
		cli    CLI
		config Config
		req    Request
		want   string
	}{
		{Claude, Config{Permission: Automatic}, Request{}, "-p|--output-format|stream-json|--verbose|--permission-mode|auto|--permission-prompts|none"},
		{Claude, Config{Permission: Allowlist, AllowedTools: tools, Model: "opus"}, Request{Session: "s1"},
			"-p|--output-format|stream-json|--verbose|--resume|s1|--model|opus|--allowedTools|Bash(npm test *)|Edit|--permission-mode|acceptEdits|--permission-prompts|none"},
		{Claude, Config{Permission: Bypass}, Request{}, "-p|--output-format|stream-json|--verbose|--permission-mode|bypassPermissions"},
		{Claude, Config{Permission: Automatic}, Request{EditOnly: ".factory"},
			"-p|--output-format|stream-json|--verbose|--permission-mode|auto|--permission-prompts|none"},
		{Claude, Config{Permission: Allowlist, AllowedTools: tools}, Request{ReadOnly: true},
			"-p|--output-format|stream-json|--verbose|--disallowedTools|Edit|Write|NotebookEdit|--allowedTools|Bash(npm test *)|Edit|--permission-mode|acceptEdits|--permission-prompts|none"},
		{OpenCode, Config{Permission: Automatic}, Request{Prompt: "-x"}, "run|--format|json|--standalone|--archived|--auto|--|-x"},
		{OpenCode, Config{Permission: Automatic}, Request{Prompt: "hi", EditOnly: ".factory"},
			"run|--format|json|--standalone|--archived|--agent|umbra-factory-limited|--auto|--|hi"},
		{OpenCode, Config{Permission: Allowlist}, Request{Prompt: "hi", ReadOnly: true},
			"run|--format|json|--standalone|--archived|--agent|umbra-factory-limited|--|hi"},
		{OpenCode, Config{Permission: Allowlist, Model: "a/b"}, Request{Prompt: "hi", Session: "s1"},
			"run|--format|json|--standalone|--archived|--session|s1|--model|a/b|--|hi"},
	} {
		test.config.Path = fakePath(t, "args")
		var got []string
		// The run itself fails, as the arguments are not a result.
		_, _ = New(test.cli, test.config).Run(context.Background(), test.req, func(e Event) {
			if err := json.Unmarshal([]byte(e.Text), &got); err != nil {
				t.Error(err)
			}
		})
		if strings.Join(got, "|") != test.want {
			t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), test.want)
		}
	}
}

func TestOpenCodeLimits(t *testing.T) {
	config := Config{Path: fakePath(t, "env OPENCODE_CONFIG_CONTENT"), Permission: Automatic}
	for _, test := range []struct {
		req  Request
		want string
	}{
		{Request{}, ""},
		{Request{EditOnly: ".factory"}, `"permissions":[{"action":"edit","resource":"*","effect":"deny"},` +
			`{"action":"edit","resource":".factory/*","effect":"allow"},{"action":"subagent","resource":"*","effect":"deny"}]`},
		{Request{ReadOnly: true}, `"permissions":[{"action":"edit","resource":"*","effect":"deny"},` +
			`{"action":"subagent","resource":"*","effect":"deny"}]`},
	} {
		var output string
		// The run itself fails, as the variable is not a result.
		_, _ = New(OpenCode, config).Run(context.Background(), test.req, func(e Event) {
			output += e.Text
		})
		if !strings.Contains(output, test.want) || strings.Contains(output, "permissions") != (test.want != "") {
			t.Errorf("%+v: got %s", test.req, output)
		}
	}
}

func TestClaudeGetsThePromptOnStdin(t *testing.T) {
	events, _, _ := run(t, Claude, "stdin")
	if !has(events, Raw, "", "hi") {
		t.Errorf("got %+v", events)
	}
}

func TestExtraEnvironment(t *testing.T) {
	runner := New(Claude, Config{Path: fakePath(t, "env EXTRA"), Permission: Automatic})
	var got string
	_, _ = runner.Run(context.Background(), Request{Prompt: "hi", Env: []string{"EXTRA=set"}}, func(e Event) { got += e.Text })
	if got != "set" {
		t.Errorf("got %q", got)
	}
}

func TestThinkingProgressIsNotLogged(t *testing.T) {
	events, _, err := run(t, Claude, `print {"type":"system","subtype":"thinking_tokens","estimated_tokens":50}`, recorded(t, claudeOutput, "success"))
	if err != nil {
		t.Fatal(err)
	}
	if has(events, Raw, "", "thinking_tokens") {
		t.Errorf("got %+v", events)
	}
}
