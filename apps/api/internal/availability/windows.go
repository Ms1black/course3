package availability

import (
	"sort"
	"time"
)

// Windows returns whole free minutes, split at local midnight. Walking real
// instants visits both occurrences of a repeated hour and skips nonexistent ones.
func Windows(start, end time.Time, zone *time.Location, rules []Rule, busy []BusyBlock, minimum int) []BusyBlock {
	at := start.UTC().Truncate(time.Minute)
	if at.Before(start) {
		at = at.Add(time.Minute)
	}
	busy = append([]BusyBlock(nil), busy...)
	sort.Slice(busy, func(i, j int) bool { return busy[i].Start.Before(busy[j].Start) })
	var out []BusyBlock
	var current BusyBlock
	flush := func() {
		if current.End.Sub(current.Start) >= time.Duration(minimum)*time.Minute && !current.Start.IsZero() {
			out = append(out, current)
		}
		current = BusyBlock{}
	}
	for next := at.Add(time.Minute); !next.After(end); at, next = next, next.Add(time.Minute) {
		for len(busy) > 0 && !busy[0].End.After(at) {
			busy = busy[1:]
		}
		free := (len(busy) == 0 || !busy[0].Start.Before(next)) && AvailableAt(at, rules, nil)
		if !current.Start.IsZero() && current.Start.In(zone).YearDay() != at.In(zone).YearDay() {
			flush()
		}
		if !free {
			flush()
			continue
		}
		if current.Start.IsZero() {
			current.Start = at
		}
		current.End = next
	}
	flush()
	return out
}
