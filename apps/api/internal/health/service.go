// Package health checks application dependencies without depending on HTTP or SQL drivers.
package health

import (
	"context"
	"errors"
	"time"
)

var ErrUnavailable = errors.New("database unavailable")

// Pinger is owned by its consumer; pgxpool satisfies it implicitly.
type Pinger interface {
	Ping(context.Context) error
}

type Service struct {
	db      Pinger
	timeout time.Duration
}

func New(db Pinger, timeout time.Duration) *Service {
	return &Service{db: db, timeout: timeout}
}

func (s *Service) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		return ErrUnavailable
	}
	return nil
}
