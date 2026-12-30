package simtest

import "testing"

func TestSelectOfGoIsNotOrdered(t *testing.T) {
	if selectIsOrdered() {
		t.Error("the select of an unchanged Go is random, but it always took the same case")
	}
}
