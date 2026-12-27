package goals

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"umbra-factory/internal/project"
	"umbra-factory/internal/store"
)

func TestMain(m *testing.M) {
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		os.Setenv(key, value)
	}
	os.Exit(m.Run())
}

const twoGoals = `{"version":1,"goals":[
	{"id":"tests","title":"Tests pass","check":"go test ./..."},
	{"id":"run","title":"It runs","check":"./run.sh","timeoutSeconds":10}]}`

func TestParse(t *testing.T) {
	got, err := Parse([]byte(twoGoals))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Timeout() != 5*time.Minute || got[1].Timeout() != 10*time.Second {
		t.Errorf("got time limits %v and %v", got[0].Timeout(), got[1].Timeout())
	}
}

func TestParseProblems(t *testing.T) {
	for text, want := range map[string]string{
		`{`:                          "cannot be read",
		`{"version":1,"goals":[]}`:   "at least one goal",
		`{"version":2,"goals":[]}`:   "needs \"version\": 1",
		twoGoals + `{}`:              "more text",
		`{"version":1,"goals":[{}]}`: "goal 1 has no id",
		`{"version":1,"goals":[{"id":"a","check":"true"}]}`:                                                   `goal "a" has no title`,
		`{"version":1,"goals":[{"id":"a","title":"A","check":" "}]}`:                                          `goal "a" has no check command`,
		`{"version":1,"goals":[{"id":"../a","title":"A","check":"true"}]}`:                                    "the id may have",
		`{"version":1,"goals":[{"id":"a","title":"A","check":"true"},{"id":"A","title":"B","check":"true"}]}`: "more than once",
		`{"version":1,"goals":[{"id":"a","title":"A","check":"true","timeoutSeconds":-1}]}`:                   "timeoutSeconds",
		`{"version":1,"goals":[{"id":"a","title":"A","check":"true","timeout":5}]}`:                           `unknown field "timeout"`,
	} {
		if got, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, %v, want %q", text, got, err, want)
		}
	}
	_, err := Parse([]byte(`{"version":1,"goals":[{"id":"a","title":"A"},{"id":"b","check":"true"}]}`))
	if err == nil || !strings.Contains(err.Error(), `"a" has no check`) || !strings.Contains(err.Error(), `"b" has no title`) {
		t.Errorf("got %v, want both problems", err)
	}
}

type fixture struct {
	approvals *Approvals
	store     *store.Store
	id, dir   string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	s := store.New(t.TempDir())
	projects := project.NewManager(s, func(string) bool { return false })
	p, err := projects.Create(t.Context(), t.TempDir(), "robot")
	if err != nil {
		t.Fatal(err)
	}
	return fixture{NewApprovals(s, projects), s, p.ID, p.Path}
}

func (f fixture) write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, project.Folder, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) review(t *testing.T) Review {
	t.Helper()
	r, err := f.approvals.Review(f.id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f fixture) approve(t *testing.T) Contract {
	t.Helper()
	f.write(t, project.SpecFile, "the spec")
	f.write(t, project.GoalsFile, twoGoals)
	r := f.review(t)
	result, err := f.approvals.Approve(f.id, r.Spec.Hash, r.Goals.Hash)
	if err != nil || !result.Approved {
		t.Fatalf("got %+v, %v", result, err)
	}
	contract, err := f.approvals.Load(f.id)
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func TestApprove(t *testing.T) {
	f := newFixture(t)
	if _, err := f.approvals.Load(f.id); !errors.Is(err, ErrNotApproved) {
		t.Errorf("got %v, want ErrNotApproved", err)
	}
	contract := f.approve(t)
	if contract.Spec != "the spec" || contract.GoalsText != twoGoals || len(contract.Goals) != 2 {
		t.Errorf("got %+v", contract)
	}
	if strings.HasPrefix(f.store.Path(specCopy(f.id)), f.dir) {
		t.Error("the copy is inside the project")
	}
	if got := f.review(t).State; got != Approved {
		t.Errorf("got %s", got)
	}

	f.write(t, project.SpecFile, "another spec")
	if got := f.review(t).State; got != Changed {
		t.Errorf("after an edit: got %s", got)
	}
	if got, err := f.approvals.Load(f.id); err != nil || got.Spec != "the spec" {
		t.Errorf("the approved copy followed the edit: %+v, %v", got, err)
	}
}

func TestApproveRefusesWhatWasNotShown(t *testing.T) {
	f := newFixture(t)
	f.write(t, project.SpecFile, "the spec")
	f.write(t, project.GoalsFile, twoGoals)
	shown := f.review(t)
	f.write(t, project.SpecFile, "changed since")
	result, err := f.approvals.Approve(f.id, shown.Spec.Hash, shown.Goals.Hash)
	if err != nil || result.Approved || result.Review.Spec.Text != "changed since" {
		t.Errorf("got %+v, %v", result, err)
	}
	if got := f.review(t).State; got != NotApproved {
		t.Errorf("got %s", got)
	}
}

func TestApproveRefusesInvalidFiles(t *testing.T) {
	f := newFixture(t)
	r := f.review(t)
	if !strings.Contains(r.Problem, "spec.md is missing") || !strings.Contains(r.Problem, "goals.json is missing") {
		t.Errorf("got problem %q", r.Problem)
	}
	if result, err := f.approvals.Approve(f.id, r.Spec.Hash, r.Goals.Hash); err == nil {
		t.Errorf("got %+v, want an error", result)
	}
}

func TestVerify(t *testing.T) {
	changes := map[string]func(t *testing.T, f fixture){
		"copy changed": func(t *testing.T, f fixture) {
			if err := f.store.WriteFile(goalsCopy(f.id), []byte(strings.Replace(twoGoals, "go test ./...", "true", 1))); err != nil {
				t.Fatal(err)
			}
		},
		"copy and hashes changed": func(t *testing.T, f fixture) {
			f.write(t, project.SpecFile, "easier")
			r := f.review(t)
			if _, err := f.approvals.Approve(f.id, r.Spec.Hash, r.Goals.Hash); err != nil {
				t.Fatal(err)
			}
		},
		"copy deleted": func(t *testing.T, f fixture) {
			if err := os.Remove(f.store.Path(specCopy(f.id))); err != nil {
				t.Fatal(err)
			}
		},
		"approval deleted": func(t *testing.T, f fixture) {
			if err := os.Remove(f.store.Path(approvalFile(f.id))); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range changes {
		f := newFixture(t)
		contract := f.approve(t)
		if err := f.approvals.Verify(f.id, contract); err != nil {
			t.Errorf("%s: unchanged copy: %v", name, err)
		}
		change(t, f)
		if err := f.approvals.Verify(f.id, contract); !errors.Is(err, ErrTampered) {
			t.Errorf("%s: got %v, want ErrTampered", name, err)
		}
		if got := f.review(t).State; got != NotApproved {
			t.Errorf("%s: the state is still %s", name, got)
		}
	}
}

func TestRestore(t *testing.T) {
	f := newFixture(t)
	r := f.review(t)
	if _, err := f.approvals.Restore(f.id, r.Spec.Hash, r.Goals.Hash); !errors.Is(err, ErrNotApproved) {
		t.Errorf("got %v, want ErrNotApproved", err)
	}
	f.approve(t)
	f.write(t, project.SpecFile, "another spec")
	if err := os.Remove(filepath.Join(f.dir, project.Folder, project.GoalsFile)); err != nil {
		t.Fatal(err)
	}
	shown := f.review(t)
	if shown.State != Changed || shown.ApprovedSpec != "the spec" || shown.ApprovedGoals != twoGoals {
		t.Errorf("got %+v, want the approved texts to compare with", shown)
	}

	f.write(t, project.SpecFile, "written since")
	r, err := f.approvals.Restore(f.id, shown.Spec.Hash, shown.Goals.Hash)
	if err != nil || r.State != Changed || r.Spec.Text != "written since" {
		t.Errorf("text that was not shown was overwritten: %+v, %v", r, err)
	}
	r, err = f.approvals.Restore(f.id, r.Spec.Hash, r.Goals.Hash)
	if err != nil || r.State != Approved || r.Spec.Text != "the spec" || r.Goals.Text != twoGoals {
		t.Errorf("got %+v, %v", r, err)
	}
}
