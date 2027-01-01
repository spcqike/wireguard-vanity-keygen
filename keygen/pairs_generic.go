//go:build !amd64 || purego

package keygen

import fp "github.com/cloudflare/circl/math/fp25519"

func (w *keyWalker) finishPairs(inv, sumA, minusV *fp.Elt) {
	w.finishPairsGo(inv, sumA, minusV)
}

func (w *keyWalker) startProducts(inv, cu *fp.Elt) {
	w.startProductsGo(inv, cu)
}

type vectorState struct{}

func (w *keyWalker) initVector()           {}
func backend(size int, scalar bool) string { return "portable" }
