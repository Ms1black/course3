package availability

import (
	"testing"
	"time"
)

func TestWindowsDST(t *testing.T) {
	z, _ := time.LoadLocation("America/New_York")
	rule, _ := NewRule("available", z.String(), []time.Weekday{time.Sunday}, 0, 240)
	for _, tc := range []struct {
		month         time.Month
		date, minutes int
	}{{3, 8, 180}, {11, 1, 300}} {
		at := time.Date(2026, tc.month, tc.date, 0, 0, 0, 0, z)
		v := Windows(at, at.Add(6*time.Hour), z, []Rule{rule}, nil, 5)
		if len(v) != 1 || int(v[0].End.Sub(v[0].Start)/time.Minute) != tc.minutes {
			t.Fatal(v)
		}
	}
}
func TestNightAndPartialBusyMinute(t *testing.T) {
	r, _ := NewRule("available", "UTC", []time.Weekday{time.Monday}, 23*60, 60)
	start := time.Date(2026, 11, 23, 23, 54, 0, 0, time.UTC)
	mid := start.Add(6 * time.Minute)
	v := Windows(start, mid.Add(12*time.Minute), time.UTC, []Rule{r}, []BusyBlock{{mid.Add(4*time.Minute + time.Second), mid.Add(5*time.Minute + time.Second)}}, 5)
	if len(v) != 2 || !v[0].End.Equal(mid) || !v[1].Start.Equal(mid.Add(6*time.Minute)) {
		t.Fatal(v)
	}
}
