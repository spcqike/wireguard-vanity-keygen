package keygen

import (
	"regexp"
	"testing"
)

func TestFilter(t *testing.T) {
	for _, exact := range []bool{false, true} {
		for _, expr := range []string{"^(ike/|ik3/)", "^(abc|Z/|+x)", "^a|b", "^(a|b.*)", "^(1|2)", "^(a|)", "^([ak]|b)", "^(aa|bb)", "^(a|B)", "^(a|\\+)", "^(A|z)", "^(a|/|9)", "^(x|y)$", "^a.*"} {
			if !exact {
				expr = "(?i)" + expr
			}
			re, err := regexp.Compile(expr)
			if err != nil {
				continue
			}
			c := New(Options{CaseSensitive: exact}, 0)
			c.RegexpMap[re] = &AtomicCounter{Value: 1}
			s := c.search()
			for i := 0; i < 65536; i++ {
				pub := Key{byte(i >> 8), byte(i), 255}
				if s.mask != 0 && s.mask>>(pub[0]>>2)&1 == 0 && s.match(pub) != nil {
					t.Fatalf("missed %s", expr)
				}
			}
		}
	}
}
