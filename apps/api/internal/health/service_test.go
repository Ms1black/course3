package health

import (
	"context"
	"errors"
	"testing"
	"time"
)

type probeFunc func(context.Context) error

func (f probeFunc) Ping(ctx context.Context) error { return f(ctx) }

func TestCheckHidesDriverErrors(t *testing.T) {
	service := New(probeFunc(func(context.Context) error {
		return errors.New("postgres://owner:secret@localhost/y")
	}), time.Second)
	if err := service.Check(context.Background()); err != ErrUnavailable {
		t.Fatalf("expected sanitized error, got %v", err)
	}
}

func TestCheckDeadlineAndCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		name := "timeout"
		if canceled {
			name = "parent canceled"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if canceled {
				cancel()
			}
			var probeErr error
			service := New(probeFunc(func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); !ok {
					t.Fatal("probe has no deadline")
				}
				<-ctx.Done()
				probeErr = ctx.Err()
				return probeErr
			}), time.Millisecond)
			if err := service.Check(ctx); err != ErrUnavailable {
				t.Fatalf("expected unavailable, got %v", err)
			}
			want := context.DeadlineExceeded
			if canceled {
				want = context.Canceled
			}
			if probeErr != want {
				t.Fatalf("probe error = %v, want %v", probeErr, want)
			}
		})
	}
}
