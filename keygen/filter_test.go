// Adapted from axllent/wireguard-vanity-keygen v1.1.0 (846a5c9), MIT. See LICENSE.
package keygen

import (
	"fmt"
	"math/bits"
	"regexp"
	"strings"
	"testing"
)

// The optimised matching must find exactly the same keys as the original expression
func TestRegexMatcher(t *testing.T) {
	patterns := []string{
		// README examples
		`word`, `^.{0,10}word`, `word1.*word2`, `^[s5][o0][l1]ar`, `^(best|next)[/+]`, `^pc7[+/]`,
		// prefix filter
		`^a`, `^[ab]+c`, `^[^a]+b`, `^([^a]c?)+b`, `^(a|bc|def)x?`, `^(?:k|s)`, `^[^a-m]`, `^a|b$`, `^a|^b`, `(^a)`, `^(^a|b)`,
		`^.b`, `^a{2}`, `^a*b`, `^(a|)b`, `^a??b`, `^(Ab|aB|a[x-z])`, `^[+/]{1}a?`, `^a+\+`, `^(a|bc)[0-4]`,
		// character classes, escapes, flags
		`[048]=$`, `^\S[[:alpha:]]k`, `^\d\d`, `^\x41`, `^\Qa+\E`, `\bab\b`, `a{2,3}`, `^[A-C]`, `^A`,
		`^(?-i)a`, `^(?-i)A`, `(?m)^a`, `^\D\W`, `^[[:^digit:]][[:upper:]]`,
	}

	var keys []Key
	w := newKeyWalker(DefaultBlock)
	for range 2 {
		w.fill()
		keys = append(keys, w.public[:]...)
	}

	for _, caseSensitive := range []bool{true, false} {
		for _, pattern := range patterns {
			for _, flag := range []string{"", "(?i)"} {
				re := regexp.MustCompile(flag + pattern)
				c := New(Options{CaseSensitive: caseSensitive}, 0)
				c.RegexpMap[re] = &AtomicCounter{Value: 1}
				s := c.search()

				for i := range keys {
					key := keys[i].String()
					if !caseSensitive {
						key = strings.ToLower(key)
					}
					if got, want := s.candidate(&keys[i]) && s.match(keys[i]) != nil, re.MatchString(key); got != want {
						t.Fatalf("%s (case-sensitive %v) on %s = %v, want %v", re, caseSensitive, key, got, want)
					}
				}
			}
		}
	}
}

func TestRegexPrefixFilter(t *testing.T) {
	tests := []struct {
		pattern string
		want    []int // number of values allowed for each character
	}{
		{`(?i)^pc7[+/]`, []int{2, 2, 1, 2}},
		{`(?i)^(best|next)[/+]`, []int{4, 2, 4, 2, 2}},
		{`(?i)^(a|bc)d`, []int{4}},
		{`(?i)^ab+c`, []int{2, 2}},
		{`(?i)^.a`, []int{64, 2}},
		{`(?i)^a?b`, nil},
		{`(?i)^a|b`, nil},
		{`(?i)word`, nil},
		{`(?i)^abcdefghijklmnop`, []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2}},
	}
	for _, tt := range tests {
		c := New(Options{}, 0)
		c.RegexpMap[regexp.MustCompile(tt.pattern)] = &AtomicCounter{Value: 1}
		m := c.search()
		if len(m.filter) != len(tt.want) {
			t.Errorf("%s: filter has %d characters, want %d", tt.pattern, len(m.filter), len(tt.want))
			continue
		}
		for i, mask := range m.filter {
			if got := bits.OnesCount64(mask); got != tt.want[i] {
				t.Errorf("%s: character %d allows %d values, want %d", tt.pattern, i, got, tt.want[i])
			}
		}
	}
}

// Exercise matching and non-matching keys at every possible byte alignment.
// Build the expected results using the original regexp, independent of filters.
func TestWindowAndLiteralMatches(t *testing.T) {
	var key Key
	for i := range key {
		key[i] = byte(i*113 + 37)
	}
	source := key.String()
	for _, exact := range []bool{false, true} {
		text, flag := source, ""
		if !exact {
			text, flag = strings.ToLower(source), "(?i)"
		}
		patterns := []string{
			"^(....){2}" + regexp.QuoteMeta(source[8:12]),
			"^.{2,6}" + regexp.QuoteMeta(source[3:7]),
			"^(.|..){4}" + regexp.QuoteMeta(source[5:9]),
			"^.{1000}z", "^(?:...){0}" + regexp.QuoteMeta(source[:3]),
			"^(.{2}){2}" + regexp.QuoteMeta(source[4:6]),
			"^(?:.{4}|.{8})" + regexp.QuoteMeta(source[8:10]),
			regexp.QuoteMeta(source[27:31]) + ".*" + regexp.QuoteMeta(source[34:36]),
			regexp.QuoteMeta(source[3:9]), "xyz.*xyz", "^.{42}.=$",
		}
		for i := 1; i <= 42; i++ {
			patterns = append(patterns, fmt.Sprintf("^.{%d}%s", i, regexp.QuoteMeta(source[i:min(i+3, 43)])))
		}
		for _, pattern := range patterns {
			re := regexp.MustCompile(flag + pattern)
			c := New(Options{CaseSensitive: exact}, 0)
			c.RegexpMap[re] = &AtomicCounter{Value: 1}
			s := c.search()
			if s.offset < 0 || s.offset > KeySize-8 || s.offset%3 != 0 || len(s.filter) > maxFilterChars {
				t.Fatalf("invalid filter at %d for %q", s.offset, pattern)
			}
			if got, want := s.candidate(&key) && s.match(key) != nil, re.MatchString(text); got != want {
				t.Fatalf("%s, exact=%v: got %v want %v", pattern, exact, got, want)
			}
		}
	}
}

func TestWindowWithOtherTargets(t *testing.T) {
	c := New(Options{CaseSensitive: true}, 0)
	c.RegexpMap[regexp.MustCompile("^.{12}xyz")] = &AtomicCounter{Value: 1}
	single := c.search()
	if single.offset != 9 || len(single.filter) != 3 {
		t.Fatalf("no window using the fixed offset: %d / %d", single.offset, len(single.filter))
	}
	c.WordMap["AAA"] = &AtomicCounter{Value: 1}
	s := c.search()
	var key Key
	if !s.candidate(&key) || s.match(key) != c.WordMap["AAA"] {
		t.Fatal("skipped literal prefix in a mixed search")
	}
}

func TestFirstTwo(t *testing.T) {
	for _, pat := range []string{"(?i)^(ike/|ik3/)", "(?i)^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/", "^[aB][0-9]", "^.[A-Z]", "^[+/]."} {
		c := New(Options{CaseSensitive: true}, 0)
		c.RegexpMap[regexp.MustCompile(pat)] = &AtomicCounter{Value: 1}
		s := c.search()
		if s.firstPair == nil {
			t.Fatalf("missing filter for %s", pat)
		}
		for i := range 1 << 16 {
			if s.firstPair[i>>4] != s.filter[:2].mayMatch(uint64(i)<<48) {
				t.Fatalf("prefix %d for %s", i, pat)
			}
		}
		c.Fast11 = true
		if c.search().firstPair != nil {
			t.Fatal("fast.11 must retain original filter")
		}
	}
}
