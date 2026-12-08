// Package availability describes local recurring availability and absolute busy intervals.
package availability

import (
	"errors"
	"time"
	_ "time/tzdata"
)

type Rule struct {
	Kind                   string
	Location               *time.Location
	Days                   [7]bool // Indexed by time.Weekday; identifies the start day for overnight rules.
	StartMinute, EndMinute int
}

func NewRule(kind, zone string, days []time.Weekday, start, end int) (Rule, error) {
	var rule Rule
	switch kind {
	case "available", "work", "study", "sleep", "sport", "travel", "busy":
	default:
		return rule, errors.New("invalid availability type")
	}
	if zone == "" || zone == "Local" {
		return rule, errors.New("explicit timezone required")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return rule, errors.New("unknown timezone")
	}
	if start < 0 || start >= 1440 || end < 0 || end >= 1440 || start == end || len(days) == 0 {
		return rule, errors.New("invalid weekly interval")
	}
	rule = Rule{Kind: kind, Location: loc, StartMinute: start, EndMinute: end}
	for _, day := range days {
		if day < 0 || day > 6 || rule.Days[day] {
			return Rule{}, errors.New("invalid weekday")
		}
		rule.Days[day] = true
	}
	return rule, nil
}

func (r Rule) Contains(at time.Time) bool {
	local := at.In(r.Location)
	minute := local.Hour()*60 + local.Minute()
	day := local.Weekday()
	if r.StartMinute < r.EndMinute {
		return r.Days[day] && minute >= r.StartMinute && minute < r.EndMinute
	}
	return r.Days[day] && minute >= r.StartMinute || r.Days[(day+6)%7] && minute < r.EndMinute
}

type BusyBlock struct{ Start, End time.Time }

// AvailableAt requires a positive availability rule and gives every exclusion priority.
func AvailableAt(at time.Time, rules []Rule, blocks []BusyBlock) bool {
	for _, b := range blocks {
		if !at.Before(b.Start) && at.Before(b.End) {
			return false
		}
	}
	available := false
	for _, r := range rules {
		if r.Contains(at) {
			if r.Kind != "available" {
				return false
			}
			available = true
		}
	}
	return available
}
