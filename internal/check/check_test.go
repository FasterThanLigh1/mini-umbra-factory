package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umbra-factory/internal/goals"
	"umbra-factory/internal/proc"
)

func TestResults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "here"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		check  string
		passed bool
		code   int
		output string
	}{
		{"test -f here && echo yes", true, 0, "yes\n"},
		{"echo out; echo err >&2; exit 3", false, 3, "out\nerr\n"},
		{"no-such-command", false, 127, "not found"},
		{"kill -9 $$", false, -1, ""},
		{"read answer", false, 1, ""},
	} {
		got, output, err := Run(t.Context(), dir, goals.Goal{ID: "g", Check: test.check})
		if err != nil {
			t.Errorf("%s: %v", test.check, err)
		}
		if got.Goal != "g" || got.Passed != test.passed || got.ExitCode != test.code || got.TimedOut {
			t.Errorf("%s: got %+v", test.check, got)
		}
		if !strings.Contains(output, test.output) {
			t.Errorf("%s: got output %q", test.check, output)
		}
	}
}

func TestTimeLimit(t *testing.T) {
	started := time.Now()
	got, output, err := Run(t.Context(), t.TempDir(), goals.Goal{ID: "g", Check: "echo begun; sleep 60", TimeoutSeconds: 1})
	if err != nil || got.Passed || !got.TimedOut || output != "begun\n" {
		t.Errorf("got %+v, %q, %v", got, output, err)
	}
	if took := time.Since(started); took > 8*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestStop(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer stop()
	if _, _, err := Run(ctx, t.TempDir(), goals.Goal{Check: "sleep 60"}); !errors.Is(err, proc.ErrStopped) {
		t.Errorf("got %v, want ErrStopped", err)
	}
}

func TestMissingFolder(t *testing.T) {
	if got, _, err := Run(t.Context(), "/no/such/folder", goals.Goal{Check: "true"}); err == nil {
		t.Errorf("got %+v, want an error", got)
	}
}

func TestLongOutputKeepsTheEnd(t *testing.T) {
	_, output, err := Run(t.Context(), t.TempDir(), goals.Goal{Check: "yes 0123456789 | head -c 5000000; echo the end"})
	if err != nil || len(output) != maxOutput || !strings.HasSuffix(output, "the end\n") {
		t.Errorf("got %d bytes, %v", len(output), err)
	}
}
