package agent

import (
	"context"
	"os"
	"strings"
	"testing"

	"umbra-factory/internal/fakecli"
)

func TestMain(m *testing.M) {
	fakecli.RunIfAsked()
	os.Exit(m.Run())
}

func fakePath(t *testing.T, steps ...string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakecli.Script, strings.Join(steps, "\n"))
	return self
}

func TestVersion(t *testing.T) {
	got, err := Version(context.Background(), fakePath(t, "warn noise", "print 2.1.0 (Fake)", "print more"))
	if err != nil || got != "2.1.0 (Fake)" {
		t.Errorf("got %q, %v", got, err)
	}
	for name, path := range map[string]string{
		"relative": "claude",
		"missing":  "/no/such/claude",
		"fails":    fakePath(t, "print 1.0", "exit 1"),
	} {
		if got, err := Version(context.Background(), path); err == nil {
			t.Errorf("%s: got %q, want an error", name, got)
		}
	}
	if got, err := Version(context.Background(), fakePath(t, "exit 0")); err == nil {
		t.Errorf("no output: got %q, want an error", got)
	}
}
