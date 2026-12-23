package simtest

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gacevicljubisa/beesim/internal/result"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// AddMetrics adds the values of the metrics of one node to into. It takes the
// metrics whose full name starts with prefix (for example "bee_pushsync_").
// The key is the name without the prefix, with the labels of the metric:
//
//	shallow_receipt
//	receipt_depth{depth="9"}
//
// A histogram gives two keys, <name>_sum and <name>_count.
//
// It panics when the collectors cannot be read, for example when two of them
// have the same metric: a result without a part of its metrics would look valid.
func AddMetrics(into result.Metrics, prefix string, cs []prometheus.Collector) {
	registry := prometheus.NewRegistry()
	registry.MustRegister(cs...)
	families, err := registry.Gather()
	if err != nil {
		panic(fmt.Errorf("gather the metrics of a node: %w", err))
	}
	for _, family := range families {
		name, ok := strings.CutPrefix(family.GetName(), prefix)
		if !ok {
			continue
		}
		for _, m := range family.Metric {
			labels := metricLabels(m)
			switch {
			case m.Counter != nil:
				into[name+labels] += m.Counter.GetValue()
			case m.Gauge != nil:
				into[name+labels] += m.Gauge.GetValue()
			case m.Histogram != nil:
				into[name+"_sum"+labels] += m.Histogram.GetSampleSum()
				into[name+"_count"+labels] += float64(m.Histogram.GetSampleCount())
			}
		}
	}
}

func metricLabels(d *dto.Metric) string {
	if len(d.Label) == 0 {
		return ""
	}
	parts := make([]string, 0, len(d.Label))
	for _, l := range d.Label {
		parts = append(parts, l.GetName()+`="`+l.GetValue()+`"`)
	}
	sort.Strings(parts)
	return "{" + strings.Join(parts, ",") + "}"
}
