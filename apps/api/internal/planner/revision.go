package planner

import (
	"context"
	a "course3/apps/api/internal/availability"
	"time"
)

type Request struct {
	Disruption *Period `json:"disruption,omitempty"`
}
type Period struct {
	Start time.Time `json:"start_at"`
	End   time.Time `json:"end_at"`
}
type Revision struct {
	ID     string    `json:"id"`
	Status string    `json:"status"`
	Start  time.Time `json:"from"`
	Base   int64     `json:"based_on_version"`
	Result
	Removed []Block `json:"removed"`
	Added   []Block `json:"added"`
}
type Store interface {
	Preview(context.Context, string, string, []int) (Result, error)
	Create(context.Context, string, string, Request) (Revision, error)
	Get(context.Context, string, string) (Revision, error)
	Approve(context.Context, string, string) (Revision, error)
}

func Proposal(s Snapshot, start time.Time, q Request) (Revision, error) {
	if q.Disruption != nil {
		d := q.Disruption
		if d.Start.IsZero() || !d.End.After(d.Start) {
			return Revision{}, ErrInvalid
		}
		for _, b := range s.Previous {
			if b.Start.Before(start) && b.End.After(start) && b.Start.Before(d.End) && d.Start.Before(b.End) {
				return Revision{}, ErrConflict
			}
		}
		s.Busy = append(s.Busy, a.BusyBlock{Start: d.Start, End: d.End})
	}
	r, e := Build(s, start)
	v := Revision{Start: start, Base: s.Base, Result: r, Status: "proposal", Added: []Block{}, Removed: []Block{}}
	if r.Deficit > 0 {
		v.Status = "infeasible"
	}
	old, newBlocks := map[Block]bool{}, map[Block]bool{}
	for _, b := range s.Previous {
		old[b] = true
	}
	for _, b := range r.Blocks {
		newBlocks[b] = true
		if !old[b] {
			v.Added = append(v.Added, b)
		}
	}
	for _, b := range s.Previous {
		if !b.Start.Before(start) && !newBlocks[b] {
			v.Removed = append(v.Removed, b)
		}
	}
	for _, b := range s.Previous {
		if b.Start.Before(start) && b.End.After(start) {
			v.Blocks = append([]Block{b}, v.Blocks...)
			break
		}
	}
	return v, e
}
