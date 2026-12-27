package agent

import "context"

// Fake is a Runner for tests of the packages that use agents.
type Fake func(ctx context.Context, req Request, onEvent func(Event)) (Result, error)

func (f Fake) Run(ctx context.Context, req Request, onEvent func(Event)) (Result, error) {
	return f(ctx, req, onEvent)
}
