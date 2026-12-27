package goals

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"umbra-factory/internal/project"
	"umbra-factory/internal/store"
)

var (
	ErrNotApproved = errors.New("the spec and goals are not approved")
	// ErrTampered means that the stored copy is not what the user approved.
	ErrTampered = errors.New("the stored copy of the approved spec or goals was changed. Review and approve them again")
)

type State string

const (
	NotApproved State = "none"
	Approved    State = "approved"
	// Changed means that the files in the project differ from the approved ones.
	Changed State = "changed"
)

// Review is what the user sees before approving.
type Review struct {
	State State        `json:"state"`
	Spec  project.File `json:"spec"`
	Goals project.File `json:"goals"`
	// List is empty when there is a problem with the goals.
	List []Goal `json:"list"`
	// Problem says why approval is not possible yet.
	Problem string `json:"problem"`
	// ApprovedSpec and ApprovedGoals are the approved texts, set only when the state is Changed.
	ApprovedSpec  string `json:"approvedSpec"`
	ApprovedGoals string `json:"approvedGoals"`
}

// ApproveResult holds the files as they are now. When Approved is false they differ from what was shown.
type ApproveResult struct {
	Approved bool   `json:"approved"`
	Review   Review `json:"review"`
}

// Contract is the approved content, which a build keeps in memory.
type Contract struct {
	Spec      string
	GoalsText string
	Goals     []Goal
}

// Hash identifies the approved content, so that a later approval of something else can be told apart.
func (c Contract) Hash() string {
	return hash(hash(c.Spec) + hash(c.GoalsText))
}

type approval struct {
	Time      time.Time `json:"time"`
	SpecHash  string    `json:"specHash"`
	GoalsHash string    `json:"goalsHash"`
}

// Approvals keeps the approved files outside the projects.
type Approvals struct {
	store    *store.Store
	projects *project.Manager
}

func NewApprovals(s *store.Store, projects *project.Manager) *Approvals {
	return &Approvals{store: s, projects: projects}
}

func file(id, name string) string {
	return filepath.Join("projects", id, name)
}

func approvalFile(id string) string { return file(id, "approval.json") }
func specCopy(id string) string     { return file(id, "approved/spec.md") }
func goalsCopy(id string) string    { return file(id, "approved/goals.json") }

// Review reads both files of the project and compares them with the approved ones.
func (a *Approvals) Review(id string) (Review, error) {
	r := Review{State: NotApproved, List: []Goal{}}
	var err error
	if r.Spec, err = a.projects.ReadFile(id, project.SpecFile); err != nil {
		return Review{}, err
	}
	if r.Goals, err = a.projects.ReadFile(id, project.GoalsFile); err != nil {
		return Review{}, err
	}
	r.List, r.Problem = check(r.Spec, r.Goals)

	contract, err := a.Load(id)
	switch {
	case errors.Is(err, ErrNotApproved), errors.Is(err, ErrTampered):
	case err != nil:
		return Review{}, err
	case contract.Spec == r.Spec.Text && contract.GoalsText == r.Goals.Text:
		r.State = Approved
	default:
		r.State = Changed
		r.ApprovedSpec, r.ApprovedGoals = contract.Spec, contract.GoalsText
	}
	return r, nil
}

func check(spec, goals project.File) ([]Goal, string) {
	var problems []string
	if strings.TrimSpace(spec.Text) == "" {
		problems = append(problems, "spec.md is missing or empty")
	}
	list := []Goal{}
	if !goals.Exists {
		problems = append(problems, "goals.json is missing")
	} else if parsed, err := Parse([]byte(goals.Text)); err != nil {
		problems = append(problems, err.Error())
	} else {
		list = parsed
	}
	return list, strings.Join(problems, "\n")
}

// Approve stores both files, but only if they still are what the user saw.
func (a *Approvals) Approve(id, specHash, goalsHash string) (ApproveResult, error) {
	r, err := a.Review(id)
	if err != nil {
		return ApproveResult{}, err
	}
	if r.Spec.Hash != specHash || r.Goals.Hash != goalsHash {
		return ApproveResult{Review: r}, nil
	}
	if r.Problem != "" {
		return ApproveResult{}, errors.New(r.Problem)
	}
	if err := a.store.WriteFile(specCopy(id), []byte(r.Spec.Text)); err != nil {
		return ApproveResult{}, err
	}
	if err := a.store.WriteFile(goalsCopy(id), []byte(r.Goals.Text)); err != nil {
		return ApproveResult{}, err
	}
	// The hashes come last: copies without matching hashes never count as approved.
	err = a.store.WriteJSON(approvalFile(id), approval{Time: time.Now(), SpecHash: hash(r.Spec.Text), GoalsHash: hash(r.Goals.Text)})
	if err != nil {
		return ApproveResult{}, err
	}
	r.State = Approved
	return ApproveResult{Approved: true, Review: r}, nil
}

// Restore puts the approved files back into the project, but only if the files there still are what
// the user saw. It returns the files as they are afterwards.
func (a *Approvals) Restore(id, specHash, goalsHash string) (Review, error) {
	r, err := a.Review(id)
	if err != nil {
		return Review{}, err
	}
	if r.Spec.Hash != specHash || r.Goals.Hash != goalsHash {
		return r, nil
	}
	contract, err := a.Load(id)
	if err != nil {
		return Review{}, err
	}
	if _, err := a.projects.SaveFile(id, project.SpecFile, contract.Spec, specHash); err != nil {
		return Review{}, err
	}
	if _, err := a.projects.SaveFile(id, project.GoalsFile, contract.GoalsText, goalsHash); err != nil {
		return Review{}, err
	}
	return a.Review(id)
}

// Load returns the approved content, ErrNotApproved or ErrTampered.
func (a *Approvals) Load(id string) (Contract, error) {
	var saved approval
	err := a.store.ReadJSON(approvalFile(id), &saved)
	if errors.Is(err, fs.ErrNotExist) {
		return Contract{}, ErrNotApproved
	}
	if err != nil {
		return Contract{}, err
	}
	spec, goals, err := a.copies(id)
	if err != nil {
		return Contract{}, err
	}
	if hash(spec) != saved.SpecHash || hash(goals) != saved.GoalsHash {
		return Contract{}, ErrTampered
	}
	list, err := Parse([]byte(goals))
	if err != nil {
		return Contract{}, fmt.Errorf("approved goals: %w", err)
	}
	return Contract{Spec: spec, GoalsText: goals, Goals: list}, nil
}

func (a *Approvals) copies(id string) (spec, goals string, err error) {
	for name, text := range map[string]*string{specCopy(id): &spec, goalsCopy(id): &goals} {
		data, err := os.ReadFile(a.store.Path(name))
		if errors.Is(err, fs.ErrNotExist) {
			return "", "", ErrTampered
		}
		if err != nil {
			return "", "", err
		}
		*text = string(data)
	}
	return spec, goals, nil
}

// Verify compares the stored copy with the content in memory. When they differ it withdraws the
// approval, because hashes that were changed along with the copy would make it look valid.
func (a *Approvals) Verify(id string, contract Contract) error {
	stored, err := a.Load(id)
	if err == nil && stored.Spec == contract.Spec && stored.GoalsText == contract.GoalsText {
		return nil
	}
	if err != nil && !errors.Is(err, ErrTampered) && !errors.Is(err, ErrNotApproved) {
		return err
	}
	if err := os.Remove(a.store.Path(approvalFile(id))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(ErrTampered, err)
	}
	return ErrTampered
}

func hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
