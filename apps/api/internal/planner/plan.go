package planner

import (
	a "course3/apps/api/internal/availability"
	"errors"
	"sort"
	"time"
)

var ErrInvalid = errors.New("invalid plan request")
var ErrConflict = errors.New("plan has changed")
var ErrMissing = errors.New("plan not found")

type Job struct {
	ID, Task          string
	Minutes, Priority int
	Split             bool
	Due               *time.Time
	Requires          []string
	Category          string
}
type Block struct {
	Job   string    `json:"subtask_id"`
	Start time.Time `json:"start_at"`
	End   time.Time `json:"end_at"`
}
type Result struct {
	Blocks       []Block  `json:"blocks"`
	Deficit      int      `json:"deficit_minutes"`
	Alternatives []string `json:"alternatives,omitempty"`
}
type Snapshot struct {
	Pref        a.Preferences
	Rules       []a.Rule
	Busy        []a.BusyBlock
	Jobs        []Job
	Previous    []Block
	LoggedToday int
	Base        int64
}

func Build(s Snapshot, start time.Time) (Result, error) {
	z, e := time.LoadLocation(s.Pref.Zone)
	if e != nil || s.Pref.Zone == "" || s.Pref.Minimum < 5 || s.Pref.Daily-s.Pref.Buffer < s.Pref.Minimum {
		return Result{}, ErrInvalid
	}
	minBlock := s.Pref.Minimum
	used := map[string]int{}
	remaining := map[string]int{}
	finished := map[string]bool{}
	jobs := append([]Job(nil), s.Jobs...)
	for _, j := range jobs {
		remaining[j.ID] = j.Minutes
	}
	busy := append([]a.BusyBlock(nil), s.Busy...)
	r := Result{Blocks: []Block{}}
	day := func(t time.Time) string { return t.In(z).Format("2006-01-02") }
	for _, b := range s.Previous {
		if b.Start.Before(start) {
			used[day(b.Start)] += int(b.End.Sub(b.Start) / time.Minute)
			if b.End.After(start) {
				busy = append(busy, a.BusyBlock{Start: b.Start, End: b.End})
				remaining[b.Job] = max(0, remaining[b.Job]-int(b.End.Sub(start)/time.Minute))
			}
		}
	}
	used[day(start)] = max(used[day(start)], s.LoggedToday)
	sort.Slice(jobs, func(i, k int) bool {
		x, y := jobs[i], jobs[k]
		if x.Due != nil && y.Due != nil && !x.Due.Equal(*y.Due) {
			return x.Due.Before(*y.Due)
		}
		if (x.Due == nil) != (y.Due == nil) {
			return x.Due != nil
		}
		if x.Priority != y.Priority {
			return x.Priority > y.Priority
		}
		if x.Minutes != y.Minutes {
			return x.Minutes > y.Minutes
		}
		return x.ID < y.ID
	})
	for _, j := range jobs {
		if remaining[j.ID] == 0 {
			finished[j.ID] = true
		}
	}
	horizon := start.In(z).AddDate(0, 0, 14)
	windows := map[string][]a.BusyBlock{}
	for i := range jobs {
		category := jobs[i].Category
		if category != "work" && category != "study" {
			category = ""
			jobs[i].Category = category
		}
		if _, ok := windows[category]; ok {
			continue
		}
		rules := append([]a.Rule(nil), s.Rules...)
		for k := range rules {
			if category != "" && rules[k].Kind == category {
				rules[k].Kind = "available"
			}
		}
		windows[category] = a.Windows(start, horizon, z, rules, busy, minBlock)
	}
	for at := start.UTC().Truncate(time.Minute); at.Before(horizon); {
		nextChange := horizon
		for category, slots := range windows {
			for len(slots) > 0 && !at.Before(slots[0].End) {
				slots = slots[1:]
			}
			windows[category] = slots
			if len(slots) == 0 {
				continue
			}
			boundary := slots[0].End
			if at.Before(slots[0].Start) {
				boundary = slots[0].Start
			}
			if boundary.Before(nextChange) {
				nextChange = boundary
			}
		}
		placed := false
		for _, j := range jobs {
			need := remaining[j.ID]
			if need == 0 {
				continue
			}
			ready := true
			for _, id := range j.Requires {
				if !finished[id] {
					ready = false
					break
				}
			}
			if !ready {
				continue
			}
			slots := windows[j.Category]
			if len(slots) == 0 || at.Before(slots[0].Start) {
				continue
			}
			end := slots[0].End
			if j.Due != nil && j.Due.Before(end) {
				end = *j.Due
			}
			n := min(need, int(end.Sub(at)/time.Minute), s.Pref.Daily-s.Pref.Buffer-used[day(at)])
			if n < need && need-n < minBlock {
				n = need - minBlock
			}
			if n < minBlock || !j.Split && n < need {
				continue
			}
			next := at.Add(time.Duration(n) * time.Minute)
			r.Blocks = append(r.Blocks, Block{j.ID, at, next})
			used[day(at)] += n
			remaining[j.ID] -= n
			finished[j.ID] = remaining[j.ID] == 0
			at = next
			placed = true
			break
		}
		if !placed {
			at = nextChange
		}
	}
	for _, j := range jobs {
		r.Deficit += remaining[j.ID]
	}
	if r.Deficit > 0 {
		r.Alternatives = []string{"Extend deadlines or availability", "Review dependencies and session lengths"}
	}
	return r, nil
}
