package main

import (
	"context"
	"errors"
)

var errRestartRequested = errors.New(
	"application restart requested",
)

// runLifecycle starts another application cycle only
// after the previous cycle has completed successfully
// with an explicit restart request.
func runLifecycle(
	ctx context.Context,
	cycle func(context.Context) error,
) error {
	if cycle == nil {
		return errors.New("application lifecycle unavailable")
	}

	for {
		if ctx.Err() != nil {
			return nil
		}

		err := cycle(ctx)

		if err != errRestartRequested {
			return err
		}

		if ctx.Err() != nil {
			return nil
		}
	}
}
