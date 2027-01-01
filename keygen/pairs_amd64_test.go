//go:build amd64 && !purego

package keygen

import (
	"fmt"
	"slices"
	"testing"

	fp "github.com/cloudflare/circl/math/fp25519"
)

// Test both dispatch options where supported, independently of the default.
// Use guarded output buffers so off-by-one writes fail this test even if
// they don't affect the ordinary search results.
func TestNativePasses(t *testing.T) {
	for _, adx := range []bool{false, true} {
		if adx && !useADX {
			continue
		}
		for _, size := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096} {
			t.Run(fmt.Sprintf("adx=%t/size=%d", adx, size), func(t *testing.T) {
				ref := newKeyWalker(size)
				n := len(ref.offsets)
				diffs := make([]fp.Elt, n+2)
				products := make([]fp.Elt, n+2)
				out := make([]Key, size+2)
				var marker fp.Elt
				for i := range marker {
					marker[i] = byte(i + 1)
				}
				diffs[0], diffs[n+1], products[0], products[n+1] = marker, marker, marker, marker
				mid := size / 2
				for round := 0; round < 3; round++ {
					c := ref.centre
					var running, want fp.Elt
					fp.SetOne(&running)
					productsAMD64(&ref.offsets[0], &diffs[1], &products[1], &running, &c.u, n, adx)
					ref.startProductsGo(&want, &c.u)
					if want != running || !slices.Equal(ref.products, products[1:n+1]) || !slices.Equal(ref.diffs, diffs[1:n+1]) {
						t.Fatalf("forward pass round %d", round)
					}
					if diffs[0] != marker || diffs[n+1] != marker || products[0] != marker || products[n+1] != marker {
						t.Fatal("scratch guard overwritten")
					}
					var sumA, minusV fp.Elt
					fp.Add(&sumA, &c.u, &montgomeryA)
					fp.Neg(&minusV, &c.v)
					fp.Inv(&running, &running)
					fp.Mul(&running, &running, &ref.diffs[mid])
					fp.Mul(&running, &running, &ref.diffs[mid-1])
					clear(out)
					for _, i := range []int{0, 1, mid + 1, size + 1} {
						out[i] = Key(marker)
					}
					pairsAMD64(&ref.offsets[0], &diffs[1], &products[1], &running, &sumA, &minusV, &out[mid+1], mid-1, adx)
					ref.finishPairsGo(&running, &sumA, &minusV)
					for _, i := range []int{0, 1, mid + 1, size + 1} {
						if out[i] != Key(marker) {
							t.Fatalf("output guard %d overwritten", i)
						}
					}
					for i := 1; i < size; i++ {
						if i != mid && ref.public[i] != out[i+1] {
							t.Fatalf("reverse pass round %d at %d", round, i)
						}
					}
					ref.fill()
				}
			})
		}
	}
}
