package simtest_test

import (
	"maps"
	"testing"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/gacevicljubisa/beesim/internal/simtest"
	"github.com/prometheus/client_golang/prometheus"
)

func TestAddMetrics(t *testing.T) {
	t.Parallel()

	counter := prometheus.NewCounter(prometheus.CounterOpts{Name: "bee_x_sent"})
	counter.Add(2)
	gauge := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "bee_x_depth"}, []string{"depth"})
	gauge.WithLabelValues("9").Set(3)
	histogram := prometheus.NewHistogram(prometheus.HistogramOpts{Name: "bee_x_seconds"})
	histogram.Observe(1.5)
	other := prometheus.NewCounter(prometheus.CounterOpts{Name: "bee_y_sent"})
	other.Inc()

	got := make(result.Metrics)
	simtest.AddMetrics(got, "bee_x_", []prometheus.Collector{counter, gauge, histogram, other})

	want := result.Metrics{
		"sent":             2,
		`depth{depth="9"}`: 3,
		"seconds_sum":      1.5,
		"seconds_count":    1,
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
