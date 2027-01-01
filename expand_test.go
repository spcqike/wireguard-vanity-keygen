package main

import (
	"fmt"
	"github.com/axllent/wireguard-vanity-keygen/keygen"
	"strings"
	"testing"
)

const example = `^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/`

func TestExpandExample(t *testing.T) {
	for _, exact := range []bool{false, true} {
		o := keygen.Options{Cores: 1, CaseSensitive: exact, LimitResults: 1}
		c := keygen.New(o, 0)
		ts, err := configure(c, []string{example}, true)
		if err != nil || len(ts) != 24 || len(c.WordMap) != 24 || len(c.RegexpMap) != 0 {
			t.Fatal(err, len(ts))
		}
		expected := map[string]bool{}
		for _, name := range []string{"Ike", "Ik3", "Stan", "St4n", "Julia", "Juli4", "Jul1a", "Jul14"} {
			for _, ch := range "HPM" {
				expected[fmt.Sprintf("%s%c/", name, ch)] = true
			}
		}
		for _, target := range ts {
			if !expected[target.name] || !target.matches(normalize(target.name+"abc", exact)) {
				t.Fatal(target.name)
			}
			delete(expected, target.name)
		}
		if len(expected) != 0 {
			t.Fatal(expected)
		}
		legacy := keygen.New(o, 0)
		if normal, e := configure(legacy, []string{example}, false); e != nil || len(normal) != 1 || len(legacy.RegexpMap) != 1 {
			t.Fatal("normal regex changed", e)
		}
	}
}
func TestExpandLimits(t *testing.T) {
	for _, expr := range []string{"(abc|def)", "^a|b", "^a.*", "^a+", "^a$", "^a?", "^(|a)", "^a[^b]", "^[a-z]{3}", "^a{43}", "^a[", "^é", "^."} {
		if _, err := expandPrefix(expr, false); err == nil {
			t.Errorf("accepted %q", expr)
		}
	}
	for _, tc := range []struct {
		pattern string
		n       int
		exact   bool
	}{
		{"^(a|A|b)", 2, false}, {"^[AaB]", 3, true}, {`^a\+[0-2]/`, 3, true}, {"^(ab|cd){1,2}", 6, true}, {"^[01]{12}", 4096, true}, {"^a(b|c)?", 3, true},
	} {
		got, err := expandPrefix(tc.pattern, tc.exact)
		if err != nil || len(got) != tc.n {
			t.Fatal(tc.pattern, err, len(got))
		}
	}
}
func TestExpandResume(t *testing.T) {
	o := keygen.Options{Cores: 2, CaseSensitive: true, LimitResults: 2}
	c := keygen.New(o, 0)
	ts, err := configure(c, []string{"^(A|B)[12]", "A1"}, true)
	if err != nil || len(ts) != 4 {
		t.Fatal(err)
	}
	p := newProgress(o, ts)
	ids := map[*keygen.AtomicCounter]int{}
	for i, tgt := range ts {
		ids[tgt.counter] = i
	}
	type hit = savedHit
	ch := make(chan hit, 8)
	c.FindTracked(func(k keygen.Pair, a *keygen.AtomicCounter) { ch <- hit{k, ids[a]} })
	close(ch)
	if len(ch) != 8 {
		t.Fatal(len(ch))
	}
	for h := range ch {
		if !strings.HasPrefix(h.Public, p.Patterns[h.Target]) {
			t.Fatal("mismatch")
		}
		if h.Target != 0 {
			p.Counts[h.Target]++
			p.Results = append(p.Results, h)
		}
	}
	next := keygen.New(o, 0)
	targets, e := configure(next, p.Patterns, false)
	if e != nil || p.restore(targets) != nil {
		t.Fatal("resume")
	}
	pairs := next.CollectToSlice()
	if len(pairs) != 2 {
		t.Fatal("missing or duplicate hits")
	}
	for _, pair := range pairs {
		if !strings.HasPrefix(pair.Public, p.Patterns[0]) {
			t.Fatal("wrong resumed prefix")
		}
	}
}
