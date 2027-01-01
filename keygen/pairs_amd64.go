//go:build amd64 && !purego

package keygen

import (
	fp "github.com/cloudflare/circl/math/fp25519"
	"golang.org/x/sys/cpu"
)

// Match the feature check in CIRCL. The general x64 path uses neither
// ADX nor BMI2, including on CPUs that have only one of the two.
var useADX = cpu.X86.HasBMI2 && cpu.X86.HasADX

// pairsAMD64 reads count entries in reverse, storing keys at offsets
// [-count,-1] and [1,count] from centre. The inputs are read-only.
//
//go:noescape
func pairsAMD64(points *montgomeryPoint, diffs, products, invPtr, sumA, minusV *fp.Elt, centre *Key, count int, adx bool)

func (w *keyWalker) finishPairs(inv, sumA, minusV *fp.Elt) {
	mid := len(w.public) / 2
	pairsAMD64(&w.offsets[0], &w.diffs[0], &w.products[0], inv, sumA, minusV, &w.public[mid], mid-1, useADX)
}

// productsAMD64 fills count entries of each scratch buffer and updates
// invPtr. newKeyWalker creates one entry per public offset.
//
//go:noescape
func productsAMD64(points *montgomeryPoint, diffs, products, invPtr, cu *fp.Elt, count int, adx bool)

func (w *keyWalker) startProducts(inv, cu *fp.Elt) {
	// Validate the full block layout before either assembly pass.
	n := len(w.offsets)
	if n < 3 || len(w.public) != 2*(n-1) || len(w.diffs) != n || len(w.products) != n {
		panic("invalid key block layout")
	}
	fp.SetOne(inv)
	productsAMD64(&w.offsets[0], &w.diffs[0], &w.products[0], inv, cu, len(w.offsets), useADX)
}
