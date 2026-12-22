package network

import (
	"sort"
	"strings"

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
func AddMetrics(into map[string]float64, prefix string, cs []prometheus.Collector) {
	for _, c := range cs {
		ch := make(chan prometheus.Metric, 256)
		go func() {
			c.Collect(ch)
			close(ch)
		}()
		for m := range ch {
			name, ok := metricName(m.Desc().String(), prefix)
			if !ok {
				continue
			}
			var d dto.Metric
			if err := m.Write(&d); err != nil {
				continue
			}
			labels := metricLabels(&d)
			switch {
			case d.Counter != nil:
				into[name+labels] += d.Counter.GetValue()
			case d.Gauge != nil:
				into[name+labels] += d.Gauge.GetValue()
			case d.Histogram != nil:
				into[name+"_sum"+labels] += d.Histogram.GetSampleSum()
				into[name+"_count"+labels] += float64(d.Histogram.GetSampleCount())
			}
		}
	}
}

// metricName takes the full name from the text form of a metric description
// and removes the prefix.
func metricName(desc, prefix string) (string, bool) {
	_, rest, ok := strings.Cut(desc, `fqName: "`)
	if !ok {
		return "", false
	}
	full, _, ok := strings.Cut(rest, `"`)
	if !ok {
		return "", false
	}
	return strings.CutPrefix(full, prefix)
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
