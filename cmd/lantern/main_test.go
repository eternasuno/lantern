package main

import (
	"context"
	"errors"
	"testing"
)

func TestFatalExitError(t *testing.T) {
	t.Parallel()

	fatalErr := errors.New("fatal terminal status error")
	shutdownErr := errors.New("shutdown failed")

	t.Run("normal shutdown without fatal cause", func(t *testing.T) {
		parentCtx, cancelParent := context.WithCancel(context.Background())
		runCtx, cancelRun := context.WithCancelCause(parentCtx)
		defer cancelRun(nil)

		cancelParent()
		if got := fatalExitError(runCtx, nil); got != nil {
			t.Fatalf("fatalExitError() = %v, want nil", got)
		}

		if got := fatalExitError(runCtx, shutdownErr); !errors.Is(got, shutdownErr) {
			t.Fatalf("fatalExitError() = %v, want %v", got, shutdownErr)
		}
	})

	t.Run("fatal cause joined with shutdown error even if parent cancels later", func(t *testing.T) {
		parentCtx, cancelParent := context.WithCancel(context.Background())
		runCtx, cancelRun := context.WithCancelCause(parentCtx)
		defer cancelRun(nil)

		cancelRun(fatalErr)
		cancelParent()

		got := fatalExitError(runCtx, shutdownErr)
		if !errors.Is(got, fatalErr) || !errors.Is(got, shutdownErr) {
			t.Fatalf("fatalExitError() = %v, want both %v and %v", got, fatalErr, shutdownErr)
		}
	})
}
