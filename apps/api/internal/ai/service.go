package ai

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrConsent     = errors.New("AI consent required")
	ErrUnavailable = errors.New("AI unavailable")
	ErrInvalid     = errors.New("invalid analysis source")
	ErrMissing     = errors.New("analysis source not found")
	ErrLimited     = errors.New("AI limit reached")
)

type Provider interface {
	Generate(context.Context, string, func() error) (string, error)
}
type Store interface {
	Source(context.Context, string, string, string) (string, error)
	Consent(context.Context, string) (bool, error)
	Save(context.Context, string, string, string, string, time.Time) (string, error)
}
type Service struct {
	store    Store
	provider Provider
	model    string
	slots    chan struct{}
}

func New(s Store, p Provider, model string) *Service {
	return &Service{s, p, model, make(chan struct{}, 2)}
}
func (s *Service) Analyze(ctx context.Context, owner, task, document string) (string, string, error) {
	if s.provider == nil {
		return "", "", ErrUnavailable
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return "", "", ErrLimited
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var checked time.Time
	consent := func() error {
		ok, e := s.store.Consent(ctx, owner)
		if e != nil {
			return e
		}
		if !ok {
			return ErrConsent
		}
		checked = time.Now().UTC()
		return nil
	}
	if e := consent(); e != nil {
		return "", "", e
	}
	source, e := s.store.Source(ctx, owner, task, document)
	if e != nil {
		return "", "", e
	}
	source = strings.TrimSpace(source)
	if source == "" || utf8.RuneCountInString(source) > 12000 {
		return "", "", ErrInvalid
	}
	draft, e := s.provider.Generate(ctx, source, consent)
	if e != nil {
		return "", "", e
	}
	id, e := s.store.Save(ctx, owner, task, s.model, draft, checked)
	return id, draft, e
}
