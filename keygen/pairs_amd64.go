//go:build amd64 && !purego

package keygen

import (
	fp "github.com/cloudflare/circl/math/fp25519"
	"golang.org/x/sys/cpu"
)

// Values are shared with the two dispatch sites in pairs_amd64.s.
const (
	modeBase uint8 = iota
	modeBMI2
	modeADX
)

func cpuMode(bmi2, adx bool) uint8 {
	if !bmi2 {
		return modeBase
	}
	if adx {
		return modeADX
	}
	return modeBMI2
}

var nativeMode = cpuMode(cpu.X86.HasBMI2, cpu.X86.HasADX)

func backend(size int, o Options) string {
	if !o.Scalar && vectorEnabled(size) {
		if !o.Fast11 && ifmaEnabled() {
			return "AVX512-IFMA x8"
		}
		return "AVX2 x4"
	}
	return [...]string{"x64", "BMI2", "BMI2+ADX"}[nativeMode]
}

// pairsAMD64 reads count entries in reverse, storing keys at offsets
// [-count,-1] and [1,count] from centre. The inputs are read-only.
//
//go:noescape
func pairsAMD64(points *montgomeryPoint, diffs, products, invPtr, sumA, minusV *fp.Elt, centre *Key, count int, mode uint8)

func (w *keyWalker) finishPairs(inv, sumA, minusV *fp.Elt) {
	if w.wide != nil {
		w.finishWide(inv, sumA, minusV)
		return
	}
	if w.vector != nil {
		w.finishVector(inv, sumA, minusV)
		return
	}
	mid := len(w.public) / 2
	pairsAMD64(&w.offsets[0], &w.diffs[0], &w.products[0], inv, sumA, minusV, &w.public[mid], mid-1, nativeMode)
}

// productsAMD64 fills count entries of each scratch buffer and updates
// invPtr. newKeyWalker creates one entry per public offset.
//
//go:noescape
func productsAMD64(points *montgomeryPoint, diffs, products, invPtr, cu *fp.Elt, count int, mode uint8)

func (w *keyWalker) startProducts(inv, cu *fp.Elt) {
	// Validate the full block layout before either assembly pass.
	n := len(w.offsets)
	if n < 3 || len(w.public) != 2*(n-1) || len(w.diffs) != n || len(w.products) != n {
		panic("invalid key block layout")
	}
	if w.wide != nil {
		w.startWide(inv, cu)
		return
	}
	if w.vector != nil {
		w.startVector(inv, cu)
		return
	}
	fp.SetOne(inv)
	productsAMD64(&w.offsets[0], &w.diffs[0], &w.products[0], inv, cu, len(w.offsets), nativeMode)
}
