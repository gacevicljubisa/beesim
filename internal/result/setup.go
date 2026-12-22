package result

import (
	"fmt"
	"strings"
)

// RunLengths writes one value for every node, with equal neighbours joined.
// values[i] is the value of counts[i] nodes: 3789 nodes with "yes" and 421
// with "no" are "3789 x yes, 421 x no". A node group that is split in its
// place gives the same text.
func RunLengths(counts []int, values []string) string {
	var parts []string
	for i := 0; i < len(values); {
		value, nodes := values[i], 0
		for ; i < len(values) && values[i] == value; i++ {
			nodes += counts[i]
		}
		parts = append(parts, fmt.Sprintf("%d x %s", nodes, value))
	}
	return strings.Join(parts, ", ")
}

// YesNo is "yes" or "no".
func YesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func (r Result) setting(name string) (Field, bool) {
	for _, f := range r.Setup {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// settingNames returns the names in the setup of a, then the names that only
// b has.
func settingNames(a, b Result) []string {
	var names []string
	for _, f := range a.Setup {
		names = append(names, f.Name)
	}
	for _, f := range b.Setup {
		if _, ok := a.setting(f.Name); !ok {
			names = append(names, f.Name)
		}
	}
	return names
}

// mainSettings writes the values that two runs must have in common.
func (r Result) mainSettings() string {
	var parts []string
	for _, f := range r.Setup {
		if f.MustMatch {
			parts = append(parts, f.Name+" "+f.Value)
		}
	}
	return strings.Join(parts, ", ")
}
