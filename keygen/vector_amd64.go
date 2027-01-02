//go:build amd64 && !purego

package keygen

import (
	"encoding/binary"
	"math/bits"
	"sync"

	fp "github.com/cloudflare/circl/math/fp25519"
	"golang.org/x/sys/cpu"
)

//go:generate go run genavx2.go

// Four independent lanes share the existing inversion in fill. Short blocks
// stay on the original backend to avoid lane setup and the scalar tail.
func vectorEnabled(size int) bool { return cpu.X86.HasAVX2 && size >= 512 }

// Assembly layout. Each vec holds four values in alternating 26/25-bit
// limbs. Tables pack each limb into 32 bits. Scratch packs the difference
// in the low word and the prefix product in the high word of each lane.
// args[0..2] and args[7] hold inputs, args[3..6] are local temporaries.

type vec [10][4]uint64
type pointVec struct{ u, v [10][4]uint32 }
type workVec vec
type vectorState struct {
	table           []pointVec
	work            []workVec
	args            *[8]vec
	product, prefix [4]fp.Elt
}

var vectorTables [13]struct {
	once  sync.Once
	table []pointVec
}

// set writes x for bias=0, or bias*p - x for the subtraction inputs.
// Reduce a local copy. Running coordinates may be non-canonical.
func (v *vec) set(i int, x fp.Elt, bias uint64) {
	fp.Modp(&x)
	for j := 0; j < 5; j++ {
		off := 51 * j
		start := min(off/8, KeySize-8)
		a := (binary.LittleEndian.Uint64(x[start:]) >> (off - start*8)) & ((1 << 51) - 1)
		lo, hi := a&((1<<26)-1), a>>26
		if bias != 0 {
			low := uint64(1<<26 - 1)
			if j == 0 {
				low -= 18
			}
			lo = bias*low - lo
			hi = bias*(1<<25-1) - hi
		}
		v[2*j][i] = lo
		v[2*j+1][i] = hi
	}
}

func (v *vec) broadcast(x fp.Elt, bias uint64) {
	v.set(0, x, bias)
	for j := range v {
		for i := 1; i < 4; i++ {
			v[j][i] = v[j][0]
		}
	}
}

func (w *keyWalker) initVector(avx2 bool) {
	n := len(w.public)
	if !vectorEnabled(n) {
		return
	}
	if !avx2 && ifmaEnabled() {
		w.initWide()
		return
	}
	t := &vectorTables[bits.TrailingZeros(uint(n))]
	t.once.Do(func() {
		// Leave the unpaired endpoint, three pairs and the block advance to Go.
		t.table = make([]pointVec, n/8-1)
		for i, p := range w.offsets[:len(t.table)*4] {
			var u, v vec
			u.set(i%4, p.u, 0)
			v.set(i%4, p.v, 0)
			for j := range u {
				t.table[i/4].u[j][i%4] = uint32(u[j][i%4])
				t.table[i/4].v[j][i%4] = uint32(v[j][i%4])
			}
		}
	})
	w.vector = &vectorState{args: new([8]vec), table: t.table, work: make([]workVec, len(t.table))}
}

// count must be positive. Both slices have count entries.
//
//go:noescape
func products4(points *pointVec, work *workVec, args *[8]vec, count int)

// positive points to centre+1 and negative to centre-4. The two regions
// grow away from the centre, each covering exactly 4*count keys.
//
//go:noescape
func pairs4(points *pointVec, work *workVec, args *[8]vec, count int, positive, negative *Key)

// selectPairs4 writes only groups whose first two bytes could match.
// groups must be non-nil with a cleared live bitmap.
//
//go:noescape
func selectPairs4(points *pointVec, work *workVec, args *[8]vec, count int, positive, negative *Key, groups *groupFilter)

func (w *keyWalker) startVector(inv, cu *fp.Elt) {
	s := w.vector
	s.args[0].broadcast(fp.Elt{1}, 0)
	s.args[1].broadcast(*cu, 2)
	if len(s.table) == 0 || len(s.table) != len(s.work) || len(s.table)*8+8 != len(w.public) {
		panic("invalid AVX2 block layout")
	}
	products4(&s.table[0], &s.work[0], s.args, len(s.table))
	// Fold the four lane totals into the same product as the scalar tail.
	fp.SetOne(inv)
	for i := range s.product {
		var h [5]uint64
		for j := range h {
			h[j] = s.args[0][2*j][i] + (s.args[0][2*j+1][i] << 26)
			if j > 0 {
				h[j] += h[j-1] >> 51
				h[j-1] &= 1<<51 - 1
			}
		}
		var f fp.Elt
		binary.LittleEndian.PutUint64(f[:], h[0]|h[1]<<51)
		binary.LittleEndian.PutUint64(f[8:], h[1]>>13|h[2]<<38)
		binary.LittleEndian.PutUint64(f[16:], h[2]>>26|h[3]<<25)
		binary.LittleEndian.PutUint64(f[24:], h[3]>>39|h[4]<<12)
		s.product[i] = f
		s.prefix[i] = *inv
		fp.Mul(inv, inv, &f)
	}
	for i := len(s.table) * 4; i < len(w.offsets); i++ {
		fp.Sub(&w.diffs[i], &w.offsets[i].u, cu)
		w.products[i] = *inv
		fp.Mul(inv, inv, &w.diffs[i])
	}
}

func (w *keyWalker) finishVector(inv, sumA, minusV *fp.Elt) {
	s := w.vector
	w.finishTail(inv, sumA, minusV, len(s.table)*4)
	// Unwind the lane totals after the tail consumed its inverses.
	for i := 3; i >= 0; i-- {
		var d fp.Elt
		fp.Mul(&d, inv, &s.prefix[i])
		fp.Mul(inv, inv, &s.product[i])
		s.args[0].set(i, d, 0)
	}
	s.args[1].broadcast(*sumA, 4)
	s.args[2].broadcast(*minusV, 0)
	s.args[7].broadcast(fp.Elt{}, 2)
	for j := range s.args[7] {
		for i := range s.args[7][j] {
			s.args[7][j][i] += s.args[2][j][i]
		}
	}
	mid := len(w.public) / 2
	if w.groups != nil {
		selectPairs4(&s.table[0], &s.work[0], s.args, len(s.table), &w.public[mid+1], &w.public[mid-4], w.groups)
		return
	}
	pairs4(&s.table[0], &s.work[0], s.args, len(s.table), &w.public[mid+1], &w.public[mid-4])
}
