package availability

import (
	"testing"
	"time"
)

func TestExclusionsOverrideAvailability(t *testing.T) {
	for _, kind := range []string{"sleep", "sport", "travel", "work", "study"} {
		rule, e := NewRule(kind, "Europe/Moscow", []time.Weekday{time.Monday}, 23*60, 7*60)
		if e != nil {
			t.Fatal(e)
		}
		open, e := NewRule("available", "Europe/Moscow", []time.Weekday{time.Tuesday}, 0, 12*60)
		if e != nil {
			t.Fatal(e)
		}
		rules := []Rule{rule, open}
		end := time.Date(2026, 11, 24, 4, 0, 0, 0, time.UTC)
		if AvailableAt(end.Add(-time.Second), rules, nil) || !AvailableAt(end, rules, nil) {
			t.Fatal(kind, "overnight boundary")
		}
		block := BusyBlock{end, end.Add(time.Hour)}
		if AvailableAt(end, rules, []BusyBlock{block}) || !AvailableAt(block.End, rules, []BusyBlock{block}) {
			t.Fatal("busy boundary")
		}
	}
}
