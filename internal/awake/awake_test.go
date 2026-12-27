package awake

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// assertions returns what macOS lists for the caffeinate processes that this test started.
func assertions(t *testing.T) string {
	t.Helper()
	// pgrep exits with an error when it finds nothing.
	pids, _ := exec.Command("pgrep", "-P", fmt.Sprint(os.Getpid()), "-x", "caffeinate").Output()
	all, err := exec.Command("pmset", "-g", "assertions").Output()
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, pid := range strings.Fields(string(pids)) {
		for line := range strings.Lines(string(all)) {
			if strings.Contains(line, "pid "+pid+"(") {
				found = append(found, line)
			}
		}
	}
	return strings.Join(found, "")
}

func TestHold(t *testing.T) {
	release, err := Hold()
	if err != nil {
		t.Fatal(err)
	}
	var got string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if got = assertions(t); strings.Contains(got, "PreventUserIdleSystemSleep") && strings.Contains(got, "PreventSystemSleep") {
			break
		}
	}
	if !strings.Contains(got, "PreventUserIdleSystemSleep") || !strings.Contains(got, "PreventSystemSleep") {
		t.Errorf("macOS lists %q", got)
	}
	release()
	if got := assertions(t); got != "" {
		t.Errorf("after release macOS still lists %q", got)
	}
}
