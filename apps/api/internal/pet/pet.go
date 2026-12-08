package pet

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrConflict = errors.New("pet state changed or reward unavailable")
var ErrInvalid = errors.New("unknown pet action")

type Streak struct {
	Days  int    `json:"days"`
	Week  []bool `json:"week"`
	Today string `json:"today"`
}

type State struct {
	Name    string  `json:"name"`
	Streak  *Streak `json:"streak,omitempty"`
	Earned  int     `json:"earned"`
	Fed     int     `json:"fed"`
	Outfit  string  `json:"outfit"`
	Version int64   `json:"version"`
}
type Store interface {
	Rename(context.Context, string, int64, string) (State, error)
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

func (s *Service) Rename(ctx context.Context, owner string, version int64, name string) (State, error) {
	name = strings.TrimSpace(name)
	if version < 1 || name == "" || utf8.RuneCountInString(name) > 24 || strings.ContainsRune(name, utf8.RuneError) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return State{}, ErrInvalid
	}
	return s.store.Rename(ctx, owner, version, name)
}
