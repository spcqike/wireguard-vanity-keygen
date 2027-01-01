//go:build amd64 && !purego

package keygen

import (
	"fmt"
	"slices"
	"testing"

	fp "github.com/cloudflare/circl/math/fp25519"
)

// Test all dispatch options where supported, independently of the default.
// Use guarded output buffers so off-by-one writes fail this test even if
// they don't affect the ordinary search results.
func TestNativePasses(t *testing.T) {
	for mode := modeBase; mode <= nativeMode; mode++ {
		for _, size := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096} {
			t.Run(fmt.Sprintf("mode=%d/size=%d", mode, size), func(t *testing.T) {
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
					productsAMD64(&ref.offsets[0], &diffs[1], &products[1], &running, &c.u, n, mode)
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
					pairsAMD64(&ref.offsets[0], &diffs[1], &products[1], &running, &sumA, &minusV, &out[mid+1], mid-1, mode)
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

func TestNativeMode(t *testing.T) {
	for _, test := range []struct {
		bmi2, adx bool
		want      uint8
	}{
		{false, false, modeBase},
		{false, true, modeBase},
		{true, false, modeBMI2},
		{true, true, modeADX},
	} {
		if got := cpuMode(test.bmi2, test.adx); got != test.want {
			t.Errorf("BMI2=%t ADX=%t got mode %d, want %d", test.bmi2, test.adx, got, test.want)
		}
	}
}

// Exercise carries at each word boundary, including noncanonical encodings
// that rarely occur in complete blocks. Only synthetic inputs are used.
func TestNativeBoundaries(t *testing.T) {
	values := []fp.Elt{{}, {1}, {19}, {38}}
	for _, n := range []int{8, 16, 24, 32} {
		var v fp.Elt
		for i := 0; i < n; i++ {
			v[i] = 0xff
		}
		values = append(values, v)
		v[n-1] = 0x7f
		values = append(values, v)
		v = fp.Elt{}
		v[n-1] = 0x80
		values = append(values, v)
	}
	one := fp.Elt{1}
	zero := fp.Elt{}
	for mode := modeBase; mode <= nativeMode; mode++ {
		for i, x := range values {
			for j, y := range values {
				point := montgomeryPoint{u: x, v: y}
				var diff, product, want fp.Elt
				running := y
				productsAMD64(&point, &diff, &product, &running, &zero, 1, mode)
				fp.Mul(&want, &x, &y)
				if running != want || product != y || diff != x {
					t.Fatalf("mode %d forward at (%d,%d)", mode, i, j)
				}
				ref := keyWalker{public: make([]Key, 4), offsets: []montgomeryPoint{point}, diffs: []fp.Elt{diff}, products: []fp.Elt{one}}
				var got [4]Key
				a, b := one, one
				pairsAMD64(&point, &diff, &one, &a, &y, &x, &got[2], 1, mode)
				ref.finishPairsGo(&b, &y, &x)
				if !slices.Equal(got[:], ref.public) {
					t.Fatalf("mode %d reverse at (%d,%d)", mode, i, j)
				}
			}
		}
	}
}
