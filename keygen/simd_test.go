package keygen

import (
	"strings"
	"testing"
)

func TestComparePaths(t *testing.T) {
	var order, out strings.Builder
	seq := []int64{100, 150, 155, 104, 96, 142, 250, 103, 91, 144}
	comparePaths(&out, func(old bool) int64 {
		v := seq[order.Len()]
		if old {
			order.WriteByte('A')
		} else {
			order.WriteByte('B')
		}
		return v
	})
	if order.String() != "ABBAABBAAB" || !strings.Contains(out.String(), "change +50.0%") {
		t.Fatalf("unexpected order or result %s %s", order.String(), out.String())
	}
}
