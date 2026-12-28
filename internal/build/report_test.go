package build

import (
	"context"
	"strings"
	"testing"
)

func assertReport(t *testing.T, f *fixture, want ...string) string {
	t.Helper()
	report, err := f.builder.Report(f.id)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range want {
		if !strings.Contains(report, text) {
			t.Errorf("%q is missing in:\n%s", text, report)
		}
	}
	return report
}

func TestReport(t *testing.T) {
	f := newFixture(t, oneTwo)
	assertReport(t, f, "no builds yet")
	f.agent = func(_ context.Context, attempt int) error {
		f.write([]string{"one", "two"}[attempt-1], "")
		return nil
	}
	record := f.run(t.Context())
	report := assertReport(t, f,
		record.ID+": passed after 2 of at most 5 attempts",
		"one (File one): passed", "two (File two): passed",
		"two (File two): failed with exit code 1", "two is missing", "one is missing", "I am done")
	if strings.Index(report, "## Attempt 2") > strings.Index(report, "## Attempt 1") {
		t.Error("the newest attempt is not first")
	}
}

func TestReportIsLimited(t *testing.T) {
	f := newFixture(t, `{"version":1,"goals":[{"id":"loud","title":"Loud","check":"head -c 90000 /dev/zero | tr '\\0' x; echo the end; exit 1"}]}`)
	f.limits.MaxAttempts = 8
	f.run(t.Context())
	report := assertReport(t, f, "## Attempt 8", "## Attempt 1", "the end")
	if len(report) > reportBytes+10_000 {
		t.Errorf("the report has %d bytes", len(report))
	}
}
