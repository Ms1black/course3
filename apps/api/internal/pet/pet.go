package pet

import (
	"context"
	"errors"
)

var ErrConflict = errors.New("pet state changed or reward unavailable")
var ErrInvalid = errors.New("unknown pet action")

type State struct {
	Earned  int    `json:"earned"`
	Fed     int    `json:"fed"`
	Outfit  string `json:"outfit"`
	Version int64  `json:"version"`
}
type Store interface {
	Read(context.Context, string) (State, error)
	Change(context.Context, string, int64, int, string, int) (State, error)
}
type Service struct{ store Store }

func New(s Store) *Service                                         { return &Service{s} }
func (s *Service) Read(c context.Context, o string) (State, error) { return s.store.Read(c, o) }
func (s *Service) Act(c context.Context, o string, version int64, action, outfit string) (State, error) {
	if version < 1 {
		return State{}, ErrInvalid
	}
	if action == "feed" && outfit == "" {
		return s.store.Change(c, o, version, 1, "", 0)
	}
	if action == "wear" {
		threshold, ok := map[string]int{"none": 0, "scarf": 3, "cap": 6, "crown": 10}[outfit]
		if ok {
			return s.store.Change(c, o, version, 0, outfit, threshold)
		}
	}
	return State{}, ErrInvalid
}
