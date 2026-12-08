package training

import (
	"context"
	"log/slog"
	"time"
)

type Trainer interface {
	Train(context.Context) error
}

func Run(ctx context.Context, trainer Trainer, timeout time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		runCtx, cancel := context.WithTimeout(ctx, timeout)
		err := trainer.Train(runCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("duration model training failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
