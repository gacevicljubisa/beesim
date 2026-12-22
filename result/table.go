package result

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// table is rows of text cells. The first column is left aligned, and so are
// the next textColumns columns; the other columns are right aligned.
type table struct {
	rows        [][]string
	textColumns int
}

func (t *table) add(cells ...string) { t.rows = append(t.rows, cells) }

func (t *table) write(w io.Writer) {
	var width []int
	for _, r := range t.rows {
		for i, c := range r {
			if i == len(width) {
				width = append(width, 0)
			}
			width[i] = max(width[i], len([]rune(c)))
		}
	}
	for _, r := range t.rows {
		var b strings.Builder
		for i, c := range r {
			pad := strings.Repeat(" ", width[i]-len([]rune(c)))
			switch {
			case i == 0:
				b.WriteString(c + pad)
			case i <= t.textColumns:
				b.WriteString("  " + c + pad)
			default:
				b.WriteString("  " + pad + c)
			}
		}
		fmt.Fprintln(w, strings.TrimRight(b.String(), " "))
	}
}

// num writes a number with about four digits.
func num(v float64) string {
	var digits int
	switch a := math.Abs(v); {
	case a >= 1000:
		digits = 0
	case a >= 100:
		digits = 1
	case a >= 10:
		digits = 2
	case a >= 1:
		digits = 3
	case a >= 0.001:
		digits = 4
	case a == 0:
		return "0"
	default:
		return strconv.FormatFloat(v, 'g', 2, 64)
	}
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

func mean(vs []float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vs {
		sum += v
	}
	return sum / float64(len(vs))
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// metricNames returns the names of all the metrics of the sets, sorted. A
// number inside a name sorts as a number: depth="9" comes before depth="10".
func metricNames(sets ...Metrics) []string {
	seen := make(map[string]bool)
	for _, m := range sets {
		for k := range m {
			seen[k] = true
		}
	}
	names := make([]string, 0, len(seen))
	for k := range seen {
		names = append(names, k)
	}
	sort.Slice(names, func(a, b int) bool { return naturalLess(names[a], names[b]) })
	return names
}

func naturalLess(a, b string) bool {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da > 0 && db > 0 {
			x, _ := strconv.Atoi(a[:da])
			y, _ := strconv.Atoi(b[:db])
			if x != y {
				return x < y
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

// digits is the number of digits at the start of s.
func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// writeSetup writes the origin and the node groups of a result.
func writeSetup(w io.Writer, r Result) {
	kind := "light node"
	if r.Origin.FullNode {
		kind = "full node"
	}
	fmt.Fprintf(w, "  origin   %s = %s, %s\n", r.Origin.Version, r.Origin.Bee, kind)
	t := &table{textColumns: 2}
	t.add("  group", "version", "bee", "nodes", "radius", "reachable", "public")
	for _, g := range r.Groups {
		t.add("  "+g.Name, g.Version, g.Bee, strconv.Itoa(g.Nodes), strconv.Itoa(int(g.Radius)), yesNo(g.Reachable), yesNo(g.Public))
	}
	t.write(w)
}

func network(r Result) string {
	return fmt.Sprintf("%d full nodes, radius %d; load %s, %d chunks", r.Nodes, r.Radius, r.Load, r.Chunks)
}
