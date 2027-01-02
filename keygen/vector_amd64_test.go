//go:build amd64 && !purego

package keygen

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"

	fp "github.com/cloudflare/circl/math/fp25519"
	"golang.org/x/sys/cpu"
)

func TestVectorDispatch(t *testing.T) {
	if unsafe.Sizeof(pointVec{}) != 320 || unsafe.Offsetof(pointVec{}.v) != 160 || unsafe.Sizeof(workVec{}) != 320 || unsafe.Sizeof(vec{}) != 320 || unsafe.Sizeof(Key{}) != 32 {
		t.Fatal("unexpected assembly layout")
	}
	for _, size := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096} {
		for _, scalar := range []bool{false, true} {
			want := size >= 512 && cpu.X86.HasAVX2 && !scalar
			o := Options{Scalar: scalar, Fast11: true}
			got := makeKeyWalker(size, o)
			if (got.vector != nil) != want || (backend(size, o) == "AVX2 x4") != want {
				t.Fatalf("dispatch size=%d scalar=%t", size, scalar)
			}
		}
	}
}

func TestVectorMatchesScalar(t *testing.T) {
	if !cpu.X86.HasAVX2 {
		t.Skip("requires AVX2")
	}
	for _, size := range []int{512, 1024, 2048, 4096} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			v, s := makeKeyWalker(size, Options{Fast11: true}), makeKeyWalker(size, Options{Scalar: true})
			// Non-aligned slices, with sentinels at both ends.
			guard := Key{0: 172, 31: 215}
			tmp := make([]Key, size+2)
			tmp[0], tmp[size+1] = guard, guard
			v.public = tmp[1 : size+1]
			for round := range 40 {
				if round%5 == 0 {
					v.reset()
					s.seek(v.next)
				}
				v.fill()
				s.fill()
				if tmp[0] != guard || tmp[size+1] != guard {
					t.Fatal("output guard overwritten")
				}
				if v.next != s.next || v.batchStart != s.batchStart || !slices.Equal(v.public, s.public) {
					t.Fatalf("mismatch in round %d", round)
				}
			}
		})
	}
}

// Synthetic values exercise reduction at 0, p, bit 255 and every limb
// boundary. The inverse input need not represent a curve point. The scalar
// reference performs the same operations on the same inputs.
func TestVectorEdges(t *testing.T) {
	if !cpu.X86.HasAVX2 {
		t.Skip("requires AVX2")
	}
	values := []fp.Elt{{}, {1}, {18}, {19}, {38}}
	for _, n := range []int{26, 51, 77, 102, 128, 153, 179, 204, 230, 255, 256} {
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
	for r, x := range values {
		for k, y := range values {
			const size = 16
			w := &keyWalker{offsets: make([]montgomeryPoint, 9), public: make([]Key, size), products: make([]fp.Elt, 9), diffs: make([]fp.Elt, 9)}
			var p pointVec
			for i := range 9 {
				u, v := values[(r+i)%len(values)], values[(k+3*i)%len(values)]
				if i == 0 {
					u, v = fp.Elt{}, fp.Elt{}
				}
				fp.Modp(&u)
				fp.Modp(&v)
				w.offsets[i] = montgomeryPoint{u, v}
				if i < 4 {
					var a, b vec
					a.set(i, u, 0)
					b.set(i, v, 0)
					for j := range a {
						p.u[j][i] = uint32(a[j][i])
						p.v[j][i] = uint32(b[j][i])
					}
				}
			}
			var want, got fp.Elt
			w.startProductsGo(&want, &x)
			w.vector = &vectorState{args: new([8]vec), table: []pointVec{p}, work: make([]workVec, 1)}
			w.startVector(&got, &x)
			fp.Modp(&want)
			fp.Modp(&got)
			if want != got {
				t.Fatalf("product at %d/%d", r, k)
			}

			// Use a nonzero synthetic inverse so a zero vector in one lane
			// cannot conceal differences in the other lanes.
			for i := range w.diffs {
				w.diffs[i] = fp.Elt{1}
				w.products[i] = fp.Elt{1}
			}
			for i := range 4 {
				w.vector.prefix[i] = fp.Elt{1}
				w.vector.product[i] = fp.Elt{1}
				for j := range 10 {
					w.vector.work[0][j][i] = 0
				}
				w.vector.work[0][0][i] = 1<<32 | 1
			}
			want, got = fp.Elt{1}, fp.Elt{1}
			w.finishPairsGo(&want, &x, &y)
			expected := slices.Clone(w.public)
			clear(w.public)
			w.finishVector(&got, &x, &y)
			if !slices.Equal(w.public, expected) {
				t.Fatalf("pair at %d/%d", r, k)
			}
			// Exercise the early rejection with the same carry-heavy data
			// and a different mandatory byte pair in every lane.
			for lane := range 4 {
				clear(w.public)
				w.groups = groupForKey(expected[size/2+1+lane])
				got = fp.Elt{1}
				w.finishVector(&got, &x, &y)
				if w.groups.live[8]&2 == 0 || !slices.Equal(w.public[9:13], expected[9:13]) {
					t.Fatalf("preview at %d/%d lane %d", r, k, lane)
				}
			}
		}
	}
}
