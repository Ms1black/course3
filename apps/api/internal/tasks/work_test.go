package tasks

import "testing"

func TestWorkForecast(t *testing.T) {
	for _, tc := range []struct {
		ratios []float64
		want   int
	}{{[]float64{2, 2}, 100}, {[]float64{1, 1, 200}, 100}, {[]float64{2, 2, 200}, 125}, {[]float64{0.1, 0.1, 0.1}, 88}} {
		if got := Forecast(100, tc.ratios); got != tc.want {
			t.Fatalf("%v: %d", tc.ratios, got)
		}
	}
}
