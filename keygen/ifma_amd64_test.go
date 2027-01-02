//go:build amd64 && !purego

package keygen

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"

	fp "github.com/cloudflare/circl/math/fp25519"
)

func TestWideLayout(t *testing.T) {
	if unsafe.Sizeof(wide{}) != 320 || unsafe.Sizeof(widePoint{}) != 640 || unsafe.Offsetof(widePoint{}.v) != 320 || unsafe.Sizeof(wideWork{}) != 640 || unsafe.Offsetof(wideWork{}.product) != 320 || unsafe.Sizeof(wideArgs{}) != 1280 || unsafe.Offsetof(wideArgs{}.biasedV) != 960 {
		t.Fatal("IFMA assembly layout")
	}
	for _, size := range []int{64, 256, 512, 1024, 2048, 4096} {
		for _, o := range []Options{{}, {Scalar: true}, {Fast11: true}} {
			w := makeKeyWalker(size, o)
			want := size >= 512 && !o.Fast11 && !o.Scalar && vectorEnabled(size) && ifmaEnabled()
			if want != (w.wide != nil) || want != (backend(size, o) == "AVX512-IFMA x8") || (w.wide != nil && w.vector != nil) {
				t.Fatalf("dispatch size=%d options=%+v", size, o)
			}
		}
	}
}
func TestWideBlocks(t *testing.T) {
	if !hasIFMA() {
		t.Skip("requires AVX512F, DQ and IFMA")
	}
	if !checkIFMA() {
		t.Fatal("IFMA startup check failed")
	}
	for _, n := range []int{512, 1024, 2048, 4096} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w, ref := allocateWalker(n), allocateWalker(n)
			w.initWide()
			pub := make([]Key, n+2)
			sentinel := Key{0: 43, 31: 67}
			pub[0], pub[n+1] = sentinel, sentinel
			w.public = pub[1 : n+1]
			for cycle := range 5 {
				if cycle == 0 || cycle == 3 {
					start := PrivateKey{0: 248, 1: 255, 2: 255, 3: 255, 31: 64}
					if cycle == 3 {
						start = PrivateKey{0: 8, 5: 53, 11: 252, 24: 1, 31: 127}
					}
					w.seek(start)
					ref.seek(start)
				}
				w.fill()
				ref.fill()
				if !slices.Equal(w.public, ref.public) {
					for i := range w.public {
						if w.public[i] != ref.public[i] {
							t.Fatalf("round %d index %d", cycle, i)
						}
					}
				}
				if pub[0] != sentinel || pub[n+1] != sentinel || w.next != ref.next || w.batchStart != ref.batchStart {
					t.Fatal("guard or block progression")
				}
			}
		})
	}
}

// Synthetic coordinates make both near-modulus and carry-heavy inputs
// reproducible. Compare both passes to the portable code without using
// a curve point or a production key.
func TestWideEdges(t *testing.T) {
	if !hasIFMA() {
		t.Skip("requires AVX512F, DQ and IFMA")
	}
	values := []fp.Elt{{}, {1}, {18}, {19}, {38}}
	for _, n := range []int{51, 102, 153, 204, 255, 256} {
		var x fp.Elt
		for i := range n {
			x[i/8] |= 1 << (i % 8)
		}
		values = append(values, x)
		if n == 255 {
			x[0] -= 18
			values = append(values, x)
			x[0]--
			values = append(values, x)
		}
	}
	const groups = 32
	const size = 16 * (groups + 1)
	w := &keyWalker{offsets: make([]montgomeryPoint, size/2+1), public: make([]Key, size), products: make([]fp.Elt, size/2+1), diffs: make([]fp.Elt, size/2+1)}
	s := &wideState{args: new(wideArgs), table: make([]widePoint, groups), work: make([]wideWork, groups)}
	w.wide = s
	for i := range w.offsets {
		p := &w.offsets[i]
		p.u = values[i%len(values)]
		p.v = values[(i/len(values))%len(values)]
		fp.Modp(&p.u)
		fp.Modp(&p.v)
		if i < groups*8 {
			s.table[i/8].u.set(i%8, p.u)
			s.table[i/8].v.set(i%8, p.v)
		}
	}
	for r, x := range values {
		// Use a nonzero product to exercise all lanes.
		centre := fp.Elt{0: 57, 18: 3, 24: byte(r)}
		var a, b fp.Elt
		w.startProductsGo(&a, &centre)
		w.startWide(&b, &centre)
		fp.Modp(&a)
		fp.Modp(&b)
		if a != b {
			t.Fatalf("forward pass %d", r)
		}
		// Give both backends the same synthetic inverse. Subtraction is
		// checked for both signs at all digit boundaries.
		a = fp.Elt{0: 143, 8: byte(r), 23: 255}
		b = a
		y := values[len(values)-1-r]
		w.startProductsGo(&a, &centre)
		a = b
		w.finishPairsGo(&a, &x, &y)
		expected := slices.Clone(w.public)
		clear(w.public)
		var scratch fp.Elt
		w.startWide(&scratch, &centre)
		w.finishWide(&b, &x, &y)
		if !slices.Equal(w.public, expected) {
			t.Fatalf("reverse pass %d", r)
		}
	}
}

// A zero slope makes the output -(sumA+u), including exact multiples
// of p. Random pairs are exceedingly unlikely to hit these boundaries.
func TestWideCanonical(t *testing.T) {
	if !hasIFMA() {
		t.Skip("requires AVX512F, DQ and IFMA")
	}
	var p fp.Elt
	for i := range p {
		p[i] = 255
	}
	p[31] = 127
	p[0] -= 18
	below := p
	below[0]--
	above := p
	above[0]++
	values := [8]fp.Elt{{}, {1}, {18}, {19}, below, p, above, {31: 128}}
	const n = 32
	for r, sum := range values {
		w := &keyWalker{offsets: make([]montgomeryPoint, 17), public: make([]Key, n), products: make([]fp.Elt, 17), diffs: make([]fp.Elt, 17)}
		s := &wideState{args: new(wideArgs), table: make([]widePoint, 1), work: make([]wideWork, 1)}
		w.wide = s
		for i := range 8 {
			w.offsets[i].u = values[i]
			s.table[0].u.set(i, w.offsets[i].u)
		}
		var inv, zero fp.Elt
		w.finishWide(&inv, &sum, &zero)
		for i := range 8 {
			var want fp.Elt
			fp.Add(&want, &values[i], &sum)
			fp.Neg(&want, &want)
			fp.Modp(&want)
			if w.public[n/2+1+i] != Key(want) || w.public[n/2-1-i] != Key(want) {
				t.Fatalf("sum %d, lane %d", r, i)
			}
		}
		selected := w.public[n/2+1+r]
		w.groups = groupForKey(selected)
		clear(w.public)
		w.finishWide(&inv, &sum, &zero)
		if w.groups.live[8]&2 == 0 || w.groups.live[7]>>63 == 0 ||
			w.public[n/2+1+r] != selected || w.public[n/2-1-r] != selected {
			t.Fatalf("filtered boundary at lane %d", r)
		}
	}
}

func TestWideGroups(t *testing.T) {
	if !hasIFMA() {
		t.Skip("requires AVX512F, DQ and IFMA")
	}
	for _, n := range []int{512, 1024, 2048, 4096} {
		w := allocateWalker(n)
		w.initWide()
		checkGroupCoverage(t, w, 8, 6)
	}
}
