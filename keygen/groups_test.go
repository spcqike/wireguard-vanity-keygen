package keygen

import (
	"fmt"
	"regexp"
	"testing"
	"unsafe"
)

func TestGroupLayout(t *testing.T) {
	var g groupFilter
	if unsafe.Offsetof(g.low) != 0 || unsafe.Offsetof(g.high) != 32 || unsafe.Offsetof(g.shifts) != 64 || unsafe.Offsetof(g.ones) != 96 || unsafe.Offsetof(g.live)+8*8 != 192 || len(g.live)*64 <= 1024 {
		t.Fatal("group bitmap layout")
	}
}

// Compare every selected group to complete unfiltered blocks. A sentinel
// lets us distinguish skipped outputs from the original point bytes.
func TestGroupCoverage(t *testing.T) {
	for _, n := range []int{512, 1024, 2048, 4096} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w := makeKeyWalker(n, Options{Fast11: true})
			if w.vector == nil {
				t.Skip("requires AVX2")
			}
			checkGroupCoverage(t, w, 4, 36)
		})
	}
}

func checkGroupCoverage(t *testing.T, w *keyWalker, width, rounds int) {
	n := len(w.public)
	ref := makeKeyWalker(n, Options{Scalar: true})
	start := PrivateKey{0: 248, 1: 255, 2: 255, 3: 255, 31: 64}
	ref.seek(start)
	w.seek(start)
	for round := range rounds {
		ref.fill()
		// Vary the mask, the sign and the location of the guaranteed match.
		at := []int{width, n - width - 1, n/2 - 1, n/2 + 1, n/2 - width, n/2 + width}[round%6]
		word := ref.public[at].String()[:2+round%3]
		c := New(Options{CaseSensitive: true, BlockSize: n}, 0)
		c.WordMap[word] = &AtomicCounter{Value: 1}
		s := c.search()
		w.groups = newGroupFilter(s.filter)
		if w.groups == nil {
			t.Fatal("missing filter")
		}
		clear(w.public)
		w.fill()
		if w.next != ref.next || w.batchStart != ref.batchStart || w.centre != ref.centre {
			t.Fatal("block progression changed")
		}
		for i, key := range ref.public {
			d := i - n/2
			k := (d + width - 1) / width
			if d < 0 {
				k = -((-d + width - 1) / width)
			}
			bit := 512 + k
			live := k == 0 || i < width || i > n-width || w.groups.live[bit/64]&(1<<(bit%64)) != 0
			if !live && s.candidate(&key) {
				t.Fatalf("dropped candidate, round %d, position %d", round, i)
			}
			if live && w.public[i] != key || !live && w.public[i] != (Key{}) {
				t.Fatalf("group output, round %d, position %d", round, i)
			}
		}
	}
}

func TestGroupSearch(t *testing.T) {
	for _, n := range []int{512, 1024, 2048, 4096} {
		start := PrivateKey{31: 64}
		ref := makeKeyWalker(n, Options{Scalar: true})
		ref.seek(start)
		ref.fill()
		for _, at := range []int{0, 1, 3, 4, 7, 8, 9, n/4 - 1, n/2 - 8, n/2 - 1, n / 2, n/2 + 1, n/2 + 4, n/2 + 8, n - 9, n - 8, n - 4, n - 3, n - 1} {
			c := New(Options{BlockSize: n, CaseSensitive: true}, 0)
			word := ref.public[at].String()
			c.RegexpMap[regexp.MustCompile("^"+regexp.QuoteMeta(word))] = &AtomicCounter{Value: 2}
			s := c.search()
			// Initialise the search as in a preceding block.
			s.run(n, func(Pair) { t.Fatal("unexpected match") })
			w := s.walker
			if (w.vector != nil || w.wide != nil) && w.groups == nil {
				t.Fatal("missing filter")
			}
			// Old bytes must never be treated as fresh work.
			for i := range w.public {
				w.public[i] = ref.public[at]
			}
			w.seek(start)
			hits := 0
			k := ref.private(at)
			got := s.run(n, func(p Pair) {
				if p.Public != word || p.Private != k.String() || w.next == ref.next {
					t.Fatal("wrong result or missing reset")
				}
				hits++
			})
			if got != at+1 || hits != 1 {
				t.Fatalf("block %d index %d attempts %d hits %d", n, at, got, hits)
			}
		}
	}
}

func TestGroupPatterns(t *testing.T) {
	for _, pat := range []string{"(?i)^(ike/|ik3/)", "(?i)^vpn", "^abcd", "^([Xx]22|[Zz]22)", "(?i)^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/", "^..x[78]", "^.{4}abc", "^.(foo|bar)"} {
		c := New(Options{BlockSize: 4096, CaseSensitive: true}, 0)
		c.RegexpMap[regexp.MustCompile(pat)] = &AtomicCounter{Value: 1}
		s := c.search()
		g := newGroupFilter(s.filter)
		if g == nil && (pat == "(?i)^(ike/|ik3/)" || pat == "(?i)^(Ik[e3]|St[a4]n|Jul[i1][a4])[HPM]/") {
			t.Fatal("missing filter for " + pat)
		}
		if g == nil {
			continue
		}
		for i := range 65536 {
			// A conservative byte-wise lookup never excludes a valid prefix.
			if !s.filter[:2].mayMatch(uint64(i>>4) << 52) {
				continue
			}
			for next := 0; next < 4; next++ {
				if len(s.filter) > 2 && s.filter[2]>>(4*(i&15)+next)&1 == 0 {
					continue
				}
				x := uint16(i>>8) | uint16(i&255)<<8
				for _, v := range []uint16{x, x - 19} {
					if !g.accepts(byte(v), byte(v>>8)) {
						t.Fatalf("omitted %x for %s", v, pat)
					}
				}
			}
		}
	}
}

func (g *groupFilter) accepts(a, b byte) bool {
	return (g.low[a>>5]>>(a&31))&(g.high[b>>5]>>(b&31))&1 != 0
}

func TestGroupMultipleTargets(t *testing.T) {
	const n = 4096
	ref := makeKeyWalker(n, Options{Scalar: true})
	start := PrivateKey{0: 248, 1: 255, 31: 64}
	ref.seek(start)
	ref.fill()
	for _, idx := range [][2]int{{8, 4096 - 8}, {512, 2030}, {2041, 2049}, {2049, 2077}, {n - 12, n - 4}} {
		c := New(Options{CaseSensitive: true, BlockSize: n}, 0)
		for _, i := range idx {
			c.WordMap[ref.public[i].String()] = &AtomicCounter{Value: 1}
		}
		s := c.search()
		s.run(n, func(Pair) { t.Fatal("unexpected match") })
		s.walker.seek(start)
		count := 0
		if got := s.run(n, func(p Pair) {
			count++
			if p.Public != ref.public[idx[0]].String() {
				t.Fatal("wrong order")
			}
		}); got != idx[0]+1 || count != 1 {
			t.Fatalf("targets %v, got %d attempts %d hits", idx, got, count)
		}
	}
}

func groupForKey(k Key) *groupFilter {
	pair := uint16(k[0])<<8 | uint16(k[1])
	return newGroupFilter(prefixFilter{1 << (pair >> 10), 1 << ((pair >> 4) & 63)})
}
