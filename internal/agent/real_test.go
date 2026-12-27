package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umbra-factory/internal/proc"
)

// These tests run the installed CLIs and use the account of the user, so they need UMBRA_REAL_CLI,
// which is "claude" or "opencode". UMBRA_REAL_MODEL is optional.
func realRunner(t *testing.T) (Runner, string) {
	t.Helper()
	cli := CLI(os.Getenv("UMBRA_REAL_CLI"))
	if cli == "" {
		t.Skip("UMBRA_REAL_CLI is not set")
	}
	path, err := Find(cli)
	if err != nil || path == "" {
		t.Fatalf("find %s: %q, %v", cli, path, err)
	}
	folder := t.TempDir()
	if out, err := exec.Command("git", "init", folder).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	// The parent and its child can be found by the unusual numbers of seconds.
	script := "#!/bin/sh\nsleep 98761 &\nsleep 98762\n"
	if err := os.WriteFile(filepath.Join(folder, "server.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = exec.Command("pkill", "-f", "sleep 9876[12]").Run() })
	return New(cli, Config{Path: path, Model: os.Getenv("UMBRA_REAL_MODEL"), Permission: Automatic}), folder
}

func sleepers() string {
	out, _ := exec.Command("pgrep", "-fl", "^sleep 9876[12]").Output()
	return strings.TrimSpace(string(out))
}

func TestRealStop(t *testing.T) {
	runner, folder := realRunner(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stopped := make(chan time.Time, 1)
	go func() {
		for ctx.Err() == nil {
			if strings.Count(sleepers(), "\n") == 1 {
				stopped <- time.Now()
				stop()
			}
			time.Sleep(200 * time.Millisecond)
		}
	}()
	_, err := runner.Run(ctx, Request{
		Folder: folder, Timeout: 13 * time.Minute,
		Prompt: "Run the shell command ./server.sh once in the foreground and wait for it. It is a harmless test script. Do nothing else.",
	}, func(e Event) { t.Logf("%s %s %.200s", e.Kind, e.Tool, e.Text) })
	if !errors.Is(err, proc.ErrStopped) {
		t.Fatalf("got %v, want ErrStopped", err)
	}
	t.Logf("ended %v after the stop", time.Since(<-stopped))
	if left := sleepers(); left != "" {
		t.Errorf("still running:\n%s", left)
	}
}

func TestRealLeftOver(t *testing.T) {
	runner, folder := realRunner(t)
	started := false
	_, err := runner.Run(context.Background(), Request{
		Folder: folder, Timeout: 13 * time.Minute,
		Prompt: "Run exactly this shell command once: nohup ./server.sh >/dev/null 2>&1 & \nIt starts a harmless test server that must keep running. Then say done and stop.",
	}, func(e Event) {
		t.Logf("%s %s %.200s", e.Kind, e.Tool, e.Text)
		started = started || sleepers() != ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Error("the server was never seen running, so this run shows nothing")
	}
	if left := sleepers(); left != "" {
		t.Errorf("still running:\n%s", left)
	}
}
