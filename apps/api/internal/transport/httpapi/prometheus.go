package httpapi

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

var latencyBounds = [...]time.Duration{time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond, 25 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond, 500 * time.Millisecond, time.Second, 5 * time.Second, 20 * time.Second}

type histogramValues struct {
	bins                       [len(latencyBounds) + 1]uint64
	elapsed                    time.Duration
	clientErrors, serverErrors uint64
}
type requestHistogram struct {
	mu     sync.Mutex
	values histogramValues
}

func (h *requestHistogram) record(elapsed time.Duration, status int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := 0
	for i < len(latencyBounds) && elapsed > latencyBounds[i] {
		i++
	}
	h.values.bins[i]++
	h.values.elapsed += elapsed
	switch status / 100 {
	case 4:
		h.values.clientErrors++
	case 5:
		h.values.serverErrors++
	}
}
func (a *api) prometheusMetrics(w http.ResponseWriter, _ *http.Request) {
	a.timings.mu.Lock()
	v := a.timings.values
	a.timings.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	fmt.Fprintln(w, "# HELP y_http_request_duration_seconds Duration of completed HTTP requests in seconds.\n# TYPE y_http_request_duration_seconds histogram")
	var count uint64
	for i, bound := range latencyBounds {
		count += v.bins[i]
		fmt.Fprintf(w, "y_http_request_duration_seconds_bucket{le=\"%g\"} %d\n", bound.Seconds(), count)
	}
	count += v.bins[len(latencyBounds)]
	fmt.Fprintf(w, "y_http_request_duration_seconds_bucket{le=\"+Inf\"} %d\ny_http_request_duration_seconds_count %d\ny_http_request_duration_seconds_sum %g\n", count, count, v.elapsed.Seconds())
	fmt.Fprintf(w, "# HELP y_http_errors_total Completed HTTP requests with error responses.\n# TYPE y_http_errors_total counter\ny_http_errors_total{class=\"4xx\"} %d\ny_http_errors_total{class=\"5xx\"} %d\n", v.clientErrors, v.serverErrors)
}
