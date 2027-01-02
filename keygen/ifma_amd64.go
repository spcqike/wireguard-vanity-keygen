//go:build amd64 && !purego

package keygen

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"os"
	"sync"

	fp "github.com/cloudflare/circl/math/fp25519"
	"golang.org/x/sys/cpu"
)

//go:generate go run genifma.go

// The assembly uses VPMADD52, VPMULLQ, and 512-bit integer instructions.
// x/sys/cpu also checks whether the OS saves the extended register state.
func hasIFMA() bool {
	return cpu.X86.HasAVX512F && cpu.X86.HasAVX512IFMA && cpu.X86.HasAVX512DQ
}

var ifmaEnabled = sync.OnceValue(func() bool {
	if !hasIFMA() {
		return false
	}
	if !checkIFMA() {
		fmt.Fprintln(os.Stderr, "AVX512-IFMA self-test failed. Falling back to AVX2.")
		return false
	}
	return true
})

// Run with fixed public test data in an isolated walker. No result or
// counter is shared with a search. No random key enters this check.
func checkIFMA() bool {
	const n = 512
	w := allocateWalker(n)
	w.initWide()
	w.seek(PrivateKey{0: 248, 1: 255, 2: 255, 3: 255, 31: 64})
	for round := 0; round < 2; round++ {
		w.fill()
		for i, key := range w.public {
			if round == 1 && i%33 != 0 {
				continue
			}
			k := w.private(i)
			if k.Public() != key {
				return false
			}
		}
	}
	// Repeat the last block with both signs of the outermost group
	// selected. Check the bitmap and the bytes before enabling the path.
	first, last := w.public[8], w.public[n-8]
	f := make(prefixFilter, 2)
	for _, key := range []Key{first, last} {
		v := binary.BigEndian.Uint16(key[:2]) >> 4
		f[0] |= 1 << (v >> 6)
		f[1] |= 1 << (v & 63)
	}
	w.groups = newGroupFilter(f)
	if w.groups == nil {
		return false
	}
	w.seek(w.batchStart)
	clear(w.public)
	w.fill()
	return w.groups.live[7]&(1<<33) != 0 && w.groups.live[8]&(1<<31) != 0 &&
		w.public[8] == first && w.public[n-8] == last
}

// The first dimension selects a radix-2^51 limb. A row is one ZMM register.
type wide [5][8]uint64
type widePoint struct{ u, v wide }
type wideWork struct{ diff, product wide }
type wideArgs struct{ running, centre, minusV, biasedV wide }
type wideState struct {
	table           []widePoint
	work            []wideWork
	args            *wideArgs
	product, prefix [8]fp.Elt
}

var wideTables [13]struct {
	once  sync.Once
	table []widePoint
}

const mask51 = 1<<51 - 1

func (v *wide) set(lane int, x fp.Elt) {
	fp.Modp(&x)
	for j := range v {
		pos := 51 * j
		start := min(pos/8, KeySize-8)
		v[j][lane] = (binary.LittleEndian.Uint64(x[start:]) >> (pos - 8*start)) & mask51
	}
}
func (v *wide) broadcast(x fp.Elt, bias uint64) {
	v.set(0, x)
	for i := range v {
		limb := v[i][0]
		if bias != 0 {
			limb = bias*primeLimb(i) - limb
		}
		for j := range v[i] {
			v[i][j] = limb
		}
	}
}
func primeLimb(i int) uint64 {
	if i == 0 {
		return mask51 - 18
	}
	return mask51
}

// Preserve the small pending carry from the last parallel reduction.
// The top limb can set bit 255, which fp25519 accepts on input.
func (v *wide) element(i int) (x fp.Elt) {
	a, b, c, d, e := v[0][i], v[1][i], v[2][i], v[3][i], v[4][i]
	b += a >> 51
	c += b >> 51
	d += c >> 51
	e += d >> 51
	binary.LittleEndian.PutUint64(x[:], a&mask51|b<<51)
	binary.LittleEndian.PutUint64(x[8:], (b&mask51)>>13|c<<38)
	binary.LittleEndian.PutUint64(x[16:], (c&mask51)>>26|d<<25)
	binary.LittleEndian.PutUint64(x[24:], (d&mask51)>>39|e<<12)
	return x
}

func (w *keyWalker) initWide() {
	size := len(w.public)
	t := &wideTables[bits.TrailingZeros(uint(size))]
	t.once.Do(func() {
		// Seven pairs, one unpaired key and the advance use the scalar tail.
		t.table = make([]widePoint, size/16-1)
		for i, p := range w.offsets[:len(t.table)*8] {
			t.table[i/8].u.set(i%8, p.u)
			t.table[i/8].v.set(i%8, p.v)
		}
	})
	w.wide = &wideState{table: t.table, work: make([]wideWork, len(t.table)), args: new(wideArgs)}
}

// Both slices have count entries. Only args.running and work are written.
//
//go:noescape
func products8(points *widePoint, work *wideWork, args *wideArgs, count int)

// With nil groups, store 8*count keys on each side of the centre.
// Otherwise write only surviving groups and set their bitmap bits.
// The pointers start at centre+1 and centre-8 and move apart.
//
//go:noescape
func pairs8(points *widePoint, work *wideWork, args *wideArgs, count int, positive, negative *Key, groups *groupFilter)

func (w *keyWalker) startWide(inv, cu *fp.Elt) {
	s := w.wide
	if len(s.table) == 0 || len(s.table) != len(s.work) || 16*(len(s.table)+1) != len(w.public) {
		panic("invalid IFMA block layout")
	}
	s.args.running.broadcast(fp.Elt{1}, 0)
	s.args.centre.broadcast(*cu, 2)
	products8(&s.table[0], &s.work[0], s.args, len(s.table))
	fp.SetOne(inv)
	for i := range s.product {
		s.product[i] = s.args.running.element(i)
		s.prefix[i] = *inv
		fp.Mul(inv, inv, &s.product[i])
	}
	for i := len(s.table) * 8; i < len(w.offsets); i++ {
		fp.Sub(&w.diffs[i], &w.offsets[i].u, cu)
		w.products[i] = *inv
		fp.Mul(inv, inv, &w.diffs[i])
	}
}

func (w *keyWalker) finishWide(inv, sumA, minusV *fp.Elt) {
	s := w.wide
	w.finishTail(inv, sumA, minusV, len(s.table)*8)
	for i := 7; i >= 0; i-- {
		var d fp.Elt
		fp.Mul(&d, inv, &s.prefix[i])
		fp.Mul(inv, inv, &s.product[i])
		s.args.running.set(i, d)
	}
	s.args.centre.broadcast(*sumA, 4)
	s.args.minusV.broadcast(*minusV, 0)
	for i := range s.args.biasedV {
		for j := range s.args.biasedV[i] {
			s.args.biasedV[i][j] = 2*primeLimb(i) + s.args.minusV[i][j]
		}
	}
	mid := len(w.public) / 2
	pairs8(&s.table[0], &s.work[0], s.args, len(s.table), &w.public[mid+1], &w.public[mid-8], w.groups)
}
