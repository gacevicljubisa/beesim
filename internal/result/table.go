package result

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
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
			if i > 0 {
				b.WriteString("  ")
			}
			if i <= t.textColumns {
				b.WriteString(c)
				b.WriteString(pad)
			} else {
				b.WriteString(pad)
				b.WriteString(c)
			}
		}
		fmt.Fprintln(w, strings.TrimRight(b.String(), " "))
	}
}

// valueTable is a table with a row for each name. get returns the value of a
// name in one result.
type valueTable struct {
	title string
	names []string
	get   func(r Result, name string) float64
}

// measuredValue returns a measured value; it is 0 when the result has none
// with the name.
func measuredValue(r Result, name string) float64 {
	for _, v := range r.Measured {
		if v.Name == name {
			return v.Value
		}
	}
	return 0
}

// metricTables returns the tables of the Bee metrics per unit of work: one for
// every role, and one for the sum over the node groups.
func metricTables(rows []Result) []valueTable {
	perUnit := ", per " + rows[0].Unit.Name
	var tables []valueTable
	for _, role := range roles(rows) {
		tables = append(tables, metricTable("BEE METRICS OF THE "+strings.ToUpper(role)+perUnit, rows, func(r Result) Metrics {
			set, _ := r.withRole(role)
			return set.Metrics
		}))
	}
	return append(tables, metricTable("BEE METRICS OF ALL NODE GROUPS"+perUnit, rows, Result.allNodes))
}

// metricTable returns the table of the metrics that of returns, per unit.
func metricTable(title string, rows []Result, of func(Result) Metrics) valueTable {
	var sets []Metrics
	for _, r := range rows {
		sets = append(sets, of(r))
	}
	return valueTable{title: title, names: metricNames(sets...), get: func(r Result, name string) float64 {
		if r.Unit.Count <= 0 {
			return 0
		}
		return of(r)[name] / float64(r.Unit.Count)
	}}
}

// roles returns the roles of the node sets of all the results.
func roles(rows []Result) []string {
	var found []string
	for _, r := range rows {
		for _, set := range r.Nodes {
			if set.Role != "" && !slices.Contains(found, set.Role) {
				found = append(found, set.Role)
			}
		}
	}
	return found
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

func meanOf(rows []Result, name string, get func(Result, string) float64) float64 {
	if len(rows) == 0 {
		return 0
	}
	var sum float64
	for _, r := range rows {
		sum += get(r, name)
	}
	return sum / float64(len(rows))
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
	names := slices.Collect(maps.Keys(seen))
	slices.SortFunc(names, naturalCompare)
	return names
}

func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da > 0 && db > 0 {
			x, _ := strconv.Atoi(a[:da])
			y, _ := strconv.Atoi(b[:db])
			if x != y {
				return cmp.Compare(x, y)
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

// digits is the number of digits at the start of s.
func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}
