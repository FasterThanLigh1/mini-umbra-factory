package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"umbra-factory/internal/factory"
)

func init() {
	application.RegisterEvent[factory.Event]("factory")
}

// Emit forwards an event to the frontend. It never waits for the page.
func Emit(event factory.Event) {
	application.Get().Event.Emit("factory", event)
}
