package desktop

import (
	"context"
	"errors"
	"testing"

	"umbra-factory/internal/factory"
)

func TestDecidesNothingWhileActive(t *testing.T) {
	operations := factory.New(func(factory.Event) {}, func() (func(), error) { return func() {}, nil })
	defer operations.StopAll()
	err := operations.Start("a", factory.Build, func(ctx context.Context, _ factory.Report) error {
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(Core{Operations: operations}, nil, nil)
	if _, err := service.ApproveSpec("a", "", ""); !errors.Is(err, factory.ErrBusy) {
		t.Errorf("approve: got %v, want ErrBusy", err)
	}
	if _, err := service.RestoreSpec("a", "", ""); !errors.Is(err, factory.ErrBusy) {
		t.Errorf("restore: got %v, want ErrBusy", err)
	}
}
