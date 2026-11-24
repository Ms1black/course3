package planner

import (
	a "course3/apps/api/internal/availability"
	"testing"
	"time"
)

func TestConstraints(t *testing.T) {
	start := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	due := start.Add(time.Hour)
	r, _ := a.NewRule("available", "UTC", []time.Weekday{time.Monday}, 540, 600)
	s := Snapshot{Pref: a.Preferences{Zone: "UTC", Daily: 60, Buffer: 10, Minimum: 5}, Rules: []a.Rule{r}, Jobs: []Job{{ID: "after", Minutes: 15, Due: &due, Requires: []string{"before"}}, {ID: "before", Minutes: 35, Due: &due}, {ID: "oversize", Minutes: 65}}}
	v, e := Build(s, start)
	if e != nil || v.Deficit != 65 || len(v.Blocks) != 2 || v.Blocks[0].Job != "before" || v.Blocks[1].Job != "after" || !v.Blocks[1].End.Equal(start.Add(50*time.Minute)) {
		t.Fatal(v, e)
	}
	s.Jobs[1].Requires = []string{"after"}
	v, e = Build(s, start)
	if e != nil || v.Deficit != 115 || len(v.Blocks) != 0 {
		t.Fatal(v, e)
	}
}
