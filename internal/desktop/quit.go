package desktop

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"umbra-factory/internal/factory"
)

// Quit asks before the app closes while operations are active or edits are unsaved. The question is a
// native dialog, because macOS can suspend the page while its window is covered.
type Quit struct {
	factory *factory.Factory
	unsaved atomic.Bool
	asking  atomic.Bool
	agreed  atomic.Bool
}

func NewQuit(f *factory.Factory) *Quit {
	return &Quit{factory: f}
}

// ShouldQuit is called on the main thread, so it must not wait for an answer.
func (q *Quit) ShouldQuit() bool {
	if q.agreed.Load() {
		return true
	}
	message := quitMessage(q.factory.Snapshot().Active, q.unsaved.Load())
	if message == "" {
		return true
	}
	if !q.asking.CompareAndSwap(false, true) {
		return false
	}
	app := application.Get()
	dialog := app.Dialog.Question().SetTitle("Quit Umbra Factory?").SetMessage(message)
	cancel := dialog.AddButton("Cancel").OnClick(func() { q.asking.Store(false) })
	quit := dialog.AddButton("Quit").OnClick(func() {
		q.agreed.Store(true)
		// Processes get a few seconds to end, which must not block the main thread.
		go func() {
			q.factory.StopAll()
			app.Quit()
		}()
	})
	dialog.SetDefaultButton(quit).SetCancelButton(cancel).Show()
	return false
}

// quitMessage returns "" when nothing would be lost.
func quitMessage(active []factory.Operation, unsaved bool) string {
	var parts []string
	switch len(active) {
	case 0:
	case 1:
		parts = append(parts, fmt.Sprintf("A %s is active. It will be stopped.", active[0].Kind))
	default:
		parts = append(parts, fmt.Sprintf("%d operations are active. They will be stopped.", len(active)))
	}
	if unsaved {
		parts = append(parts, "Unsaved edits in step files will be lost.")
	}
	return strings.Join(parts, "\n\n")
}
