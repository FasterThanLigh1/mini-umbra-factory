package desktop

import (
	"strings"
	"testing"

	"umbra-factory/internal/factory"
)

func TestQuitMessage(t *testing.T) {
	build := factory.Operation{Project: "a", Kind: factory.Build}
	for _, test := range []struct {
		active  []factory.Operation
		unsaved bool
		want    []string
	}{
		{active: []factory.Operation{build}, want: []string{"A build is active"}},
		{active: []factory.Operation{build, build}, want: []string{"2 operations are active"}},
		{unsaved: true, want: []string{"Unsaved edits"}},
		{active: []factory.Operation{build}, unsaved: true, want: []string{"A build is active", "Unsaved edits"}},
	} {
		got := quitMessage(test.active, test.unsaved)
		for _, want := range test.want {
			if !strings.Contains(got, want) {
				t.Errorf("got %q, want %q in it", got, want)
			}
		}
	}
	if got := quitMessage(nil, false); got != "" {
		t.Errorf("got %q, want no question", got)
	}
}

func TestQuitsWithoutQuestionWhenIdle(t *testing.T) {
	if !NewQuit(factory.New(func(factory.Event) {}, nil)).ShouldQuit() {
		t.Error("an idle app must quit at once")
	}
}
