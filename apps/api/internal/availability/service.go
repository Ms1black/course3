package availability

import (
	"context"
	"errors"
	"time"
)

var ErrInvalid = errors.New("invalid availability")
var ErrConflict = errors.New("preferences version conflict")
var ErrMissing = errors.New("preferences not configured")

type Preferences struct {
	Zone                   string
	Daily, Buffer, Minimum int
	Version                int64
}
type Weekly struct {
	ID, Kind, Zone string
	Days           []time.Weekday
	Start, End     int
}
type Block struct {
	ID, Kind string
	BusyBlock
}
type Store interface {
	RemoveInterval(context.Context, string, string, bool) error
	Preferences(context.Context, string) (Preferences, error)
	Save(context.Context, string, Preferences) (Preferences, error)
	Rules(context.Context, string) ([]Weekly, error)
	AddRule(context.Context, string, Weekly) (Weekly, error)
	Blocks(context.Context, string) ([]Block, error)
	AddBlock(context.Context, string, Block) (Block, error)
}
type Service struct{ store Store }

func New(s Store) *Service { return &Service{s} }
func (s *Service) Preferences(c context.Context, o string) (Preferences, error) {
	return s.store.Preferences(c, o)
}
func (s *Service) Save(c context.Context, o string, p Preferences) (Preferences, error) {
	_, e := time.LoadLocation(p.Zone)
	if e != nil || p.Zone == "" || p.Zone == "Local" || p.Version < 0 || p.Daily < 5 || p.Daily > 1440 || p.Buffer < 0 || p.Minimum < 5 || p.Minimum > p.Daily-p.Buffer {
		return Preferences{}, ErrInvalid
	}
	return s.store.Save(c, o, p)
}
func (s *Service) Rules(c context.Context, o string) ([]Weekly, error) { return s.store.Rules(c, o) }
func (s *Service) AddRule(c context.Context, o string, w Weekly) (Weekly, error) {
	if _, e := NewRule(w.Kind, w.Zone, w.Days, w.Start, w.End); e != nil {
		return Weekly{}, ErrInvalid
	}
	return s.store.AddRule(c, o, w)
}
func (s *Service) Blocks(c context.Context, o string) ([]Block, error) { return s.store.Blocks(c, o) }
func (s *Service) AddBlock(c context.Context, o string, b Block) (Block, error) {
	switch b.Kind {
	case "sleep", "sport", "travel", "busy":
	default:
		return Block{}, ErrInvalid
	}
	if b.Start.IsZero() || !b.Start.Before(b.End) || !b.Start.Truncate(time.Microsecond).Before(b.End.Truncate(time.Microsecond)) {
		return Block{}, ErrInvalid
	}
	b.Start = b.Start.UTC()
	b.End = b.End.UTC()
	return s.store.AddBlock(c, o, b)
}

// Available loads the owner's recurring and one-off constraints for the requested instant.
func (s *Service) Available(ctx context.Context, owner string, at time.Time) (bool, error) {
	weekly, e := s.Rules(ctx, owner)
	if e != nil {
		return false, e
	}
	rules := make([]Rule, 0, len(weekly))
	for _, w := range weekly {
		r, e := NewRule(w.Kind, w.Zone, w.Days, w.Start, w.End)
		if e != nil {
			return false, e
		}
		rules = append(rules, r)
	}
	stored, e := s.Blocks(ctx, owner)
	if e != nil {
		return false, e
	}
	blocks := make([]BusyBlock, 0, len(stored))
	for _, b := range stored {
		blocks = append(blocks, b.BusyBlock)
	}
	return AvailableAt(at, rules, blocks), nil
}

func (s *Service) RemoveInterval(c context.Context, owner, id string, weekly bool) error {
	return s.store.RemoveInterval(c, owner, id, weekly)
}
