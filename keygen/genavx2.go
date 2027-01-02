//go:build ignore

// Generate the two four-lane passes in vector_amd64.s. Run with go generate.
// Keep the scalar reference in incremental.go as the specification.
package main

import (
	"bytes"
	"fmt"
	"os"
)

var out bytes.Buffer

func emit(format string, args ...any) { fmt.Fprintf(&out, "    "+format+"\n", args...) }
func raw(line string)                 { fmt.Fprintln(&out, line) }
func constant(r, n int) {
	emit("MOVQ $%d, R10", n)
	emit("VMOVQ R10, X%d", r)
	emit("VPBROADCASTQ X%d, Y%d", r, r)
}

// Slots in the caller's args array, in units of one vec (320 bytes).
type slot int

const (
	running slot = iota
	centre
	minusV
	divisor
	slope
	bias
	scaled
	biasedV
	// The two halves of each work word share a load address.
	diff
	prefix
)

func (s slot) at(i int) string {
	if s == diff || s == prefix {
		return fmt.Sprintf("%d(DI)", i*32)
	}
	return fmt.Sprintf("%d(AX)", int(s)*320+i*32)
}

func entry(name string, size int) {
	raw("")
	raw(fmt.Sprintf("TEXT ·%s(SB), NOSPLIT, $0-%d", name, size))
	emit("MOVQ points+0(FP), SI")
	emit("MOVQ work+8(FP), DI")
	emit("MOVQ args+16(FP), AX")
	emit("MOVQ count+24(FP), CX")
	constant(15, 19)
}

// Carry both halves independently, then carry once more across their
// boundaries. Limbs 1 and 6 can have a small excess. Keep that excess in
// the next multiply, or propagate it before serializing a public value.
func carry() {
	constant(12, 1<<26-1)
	constant(13, 1<<25-1)
	for _, i := range []int{0, 1, 2, 3, 4, 0} {
		for _, j := range []int{i, i + 5} {
			emit("VPSRLQ $%d, Y%d, Y%d", 26-j%2, j, 10+j/5)
			emit("VPAND Y%d, Y%d, Y%d", 12+j%2, j, j)
		}
		if i == 4 {
			emit("VPMULUDQ Y15, Y11, Y11")
		}
		for _, j := range []int{i, i + 5} {
			k := (j + 1) % 10
			emit("VPADDQ Y%d, Y%d, Y%d", 10+j/5, k, k)
		}
	}
}

// Keep the full code path for --fast11, broad expressions and tests.
// In the filtered path form each numerator directly from the table,
// and retain the result in registers for the initial byte checks.
type variant struct{ filtered, negative bool }

// Convolution in alternating 26/25-bit limbs. Odd*odd needs a factor of
// two. Terms wrapping past bit 254 use 2^255 = 19 mod p. Only x can be
// biased (at most three limb widths). y is always a carried value, so
// its scaled words fit 32 bits. All partial sums fit unsigned 64 bits.
// For a square, add the saved subtraction bias, compute each off-diagonal
// term once with factor two, then leave the result in Y0..Y9 for packing.
func (path variant) multiply(x, y, dst slot, reuseScaled bool) {
	square := x == y
	start := 1
	if square {
		start = 5
	}
	if !reuseScaled {
		for i := start; i < 10; i++ {
			emit("VPMULUDQ %s, Y15, Y10", y.at(i))
			emit("VMOVDQU Y10, %s", scaled.at(i))
		}
	}
	if square {
		for i := range 10 {
			if !path.filtered || i == 0 || i >= 8 {
				emit("VMOVDQU %s, Y%d", bias.at(i), i)
			} else {
				emit("VMOVDQU %s, Y%d", centre.at(i), i)
				emit("VPMOVZXDQ %d(SI), Y12", 16*i)
				emit("VPSUBQ Y12, Y%d, Y%d", i, i)
			}
		}
	}
	if path.filtered && !square {
		emit("VMOVDQU %s, Y13", y.at(0))
		emit("VMOVDQU %s, Y14", y.at(1))
	}
	for j := range 10 {
		if path.filtered && x == slope && !square {
			emit("VPMOVZXDQ %d(SI), Y10", 160+j*16)
			if path.negative {
				emit("VMOVDQU %s, Y11", biasedV.at(j))
				emit("VPSUBQ Y10, Y11, Y10")
			} else {
				emit("VPADDQ %s, Y10, Y10", minusV.at(j))
			}
		} else {
			emit("VMOVDQU %s, Y10", x.at(j))
		}
		if x == prefix {
			emit("VPSRLQ $32, Y10, Y10")
		}
		if j%2 != 0 || square {
			emit("VPADDQ Y10, Y10, Y11")
		}
		if square && j%2 != 0 {
			emit("VPADDQ Y11, Y11, Y13")
		}
		for k := range 10 {
			if square && k < j {
				continue
			}
			idx := (j + k) % 10
			factor := 0
			if j%2 != 0 && k%2 != 0 {
				factor++
			}
			if square && j != k {
				factor++
			}
			src := y
			if j+k >= 10 {
				src = scaled
			}
			z := 12
			if j == 0 && !square {
				z = idx
			}
			a := src.at(k)
			if path.filtered && !square && src == y && k < 2 {
				a = fmt.Sprintf("Y%d", 13+k)
			}
			emit("VPMULUDQ %s, Y%d, Y%d", a, [3]int{10, 11, 13}[factor], z)
			if z == 12 {
				emit("VPADDQ Y12, Y%d, Y%d", idx, idx)
			}
		}
	}
	carry()
	if !square && (!path.filtered || x != slope) {
		for i := range 10 {
			emit("VMOVDQU Y%d, %s", i, dst.at(i))
		}
	}
}

// Join adjacent limbs, normalize, then conditionally subtract p. After
// folding the high carry, only the bottom limb may exceed its mask.
// A value is >= p exactly when the upper four limbs are all ones and
// adding 19 to the low limb would carry. Handle each lane independently.
func canonical(negative bool) {
	for i := range 5 {
		emit("VPSLLQ $26, Y%d, Y%d", 2*i+1, 2*i+1)
		emit("VPADDQ Y%d, Y%d, Y%d", 2*i+1, 2*i, i)
	}
	constant(14, 1<<51-1)
	for i := range 5 {
		emit("VPSRLQ $51, Y%d, Y5", i)
		emit("VPAND Y14, Y%d, Y%d", i, i)
		if i == 4 {
			emit("VPMULUDQ Y15, Y5, Y5")
		}
		emit("VPADDQ Y5, Y%d, Y%d", (i+1)%5, (i+1)%5)
	}
	emit("VPAND Y2, Y1, Y5")
	emit("VPAND Y4, Y3, Y6")
	emit("VPAND Y5, Y6, Y5")
	emit("VPCMPEQQ Y14, Y5, Y5")
	emit("VPADDQ Y15, Y0, Y6")
	emit("VPCMPGTQ Y14, Y6, Y6")
	emit("VPAND Y5, Y6, Y5")
	emit("VPAND Y15, Y5, Y5")
	emit("VPADDQ Y5, Y0, Y0")
	for i := range 4 {
		emit("VPSRLQ $51, Y%d, Y5", i)
		emit("VPAND Y14, Y%d, Y%d", i, i)
		emit("VPADDQ Y5, Y%d, Y%d", i+1, i+1)
	}
	emit("VPAND Y14, Y4, Y4")

	// Pack into 64-bit words and transpose back to four little-endian keys.
	for i := range 4 {
		emit("VPSLLQ $%d, Y%d, Y5", 51-13*i, i+1)
		if i > 0 {
			emit("VPSRLQ $%d, Y%d, Y%d", 13*i, i, i)
		}
		emit("VPOR Y5, Y%d, Y%d", i, i)
	}
	for _, i := range []int{0, 2} {
		emit("VPUNPCKLQDQ Y%d, Y%d, Y%d", i+1, i, i+4)
		emit("VPUNPCKHQDQ Y%d, Y%d, Y%d", i+1, i, i+5)
	}
	for i := range 4 {
		emit("VPERM2I128 $%d, Y%d, Y%d, Y%d", 32+17*(i/2), 6+i%2, 4+i%2, i)
		if negative {
			emit("VMOVDQU Y%d, %d(R9)", i, (3-i)*32)
		} else {
			emit("VMOVDQU Y%d, %d(R8)", i, i*32)
		}
	}
}

func forward() {
	entry("products4", 32)
	raw("fwd:")
	for i := range 10 {
		emit("VPMOVZXDQ %d(SI), Y0", 16*i)
		emit("VPADDQ %s, Y0, Y0", centre.at(i))
		emit("VMOVDQU %s, Y1", running.at(i))
		emit("VPSLLQ $32, Y1, Y1")
		emit("VPOR Y1, Y0, Y0")
		emit("VMOVDQU Y0, %s", diff.at(i))
	}
	variant{}.multiply(diff, running, running, false)
	emit("ADDQ $320, SI")
	emit("ADDQ $320, DI")
	emit("DECQ CX")
	emit("JNZ fwd")
	emit("VZEROUPPER")
	emit("RET")
}

// Evaluate columns 0, 8 and 9 of the same biased square as multiply.
// Let q = (h9 + (h8 >> 26)) >> 25. Removing q*p leaves the low bytes
// of h0+19*q, since every omitted column starts at bit 26 or higher.
// The top two columns now contribute <2^255, and the remaining eight
// unsigned 64-bit columns start at or below bit 179. Together with
// 19*q the result is below 2p. Thus only one more +19 is possible.
// The byte tables allow both cases. Every survivor is fully evaluated.
// Preserve Y0..Y9 for the full square. Y15 holds the constant 19.
func preview() {
	// column zero
	emit("VPMULUDQ Y9, Y1, Y10")
	emit("VPMULUDQ Y7, Y3, Y13")
	emit("VPADDQ Y13, Y10, Y10")
	emit("VPADDQ Y10, Y10, Y10")
	for _, j := range []int{2, 4, 5} {
		emit("VPMULUDQ Y%d, Y%d, Y13", 10-j, j)
		emit("VPADDQ Y13, Y10, Y10")
	}
	emit("VPADDQ Y10, Y10, Y10")
	// Only the low 16 bits of this product enter the lookup.
	emit("VPMULUDQ Y15, Y10, Y10")
	emit("VPMULUDQ Y0, Y0, Y13")
	emit("VPADDQ Y13, Y10, Y10")
	emit("VPADDQ %s, Y10, Y10", bias.at(0))
	// column 8
	emit("VPMULUDQ Y7, Y1, Y11")
	emit("VPMULUDQ Y5, Y3, Y13")
	emit("VPADDQ Y13, Y11, Y11")
	emit("VPADDQ Y11, Y11, Y11")
	for _, j := range []int{0, 2} {
		emit("VPMULUDQ Y%d, Y%d, Y13", 8-j, j)
		emit("VPADDQ Y13, Y11, Y11")
	}
	emit("VPMULUDQ Y9, Y15, Y13")
	emit("VPMULUDQ Y9, Y13, Y13")
	emit("VPADDQ Y13, Y11, Y11")
	emit("VPADDQ Y11, Y11, Y11")
	emit("VPMULUDQ Y4, Y4, Y13")
	emit("VPADDQ Y13, Y11, Y11")
	emit("VPADDQ %s, Y11, Y11", bias.at(8))
	// column 9
	emit("VPMULUDQ Y0, Y9, Y12")
	for j := 1; j < 5; j++ {
		emit("VPMULUDQ Y%d, Y%d, Y13", j, 9-j)
		emit("VPADDQ Y13, Y12, Y12")
	}
	emit("VPADDQ Y12, Y12, Y12")
	emit("VPADDQ %s, Y12, Y12", bias.at(9))
	emit("VPSRLQ $26, Y11, Y11")
	emit("VPADDQ Y11, Y12, Y12")
	emit("VPSRLQ $25, Y12, Y12")
	emit("VPMULUDQ Y15, Y12, Y12")
	emit("VPADDQ Y12, Y10, Y10")
	emit("VPSRLQ $8, Y10, Y11")
	emit("VPSRLQ $5, Y10, Y12")
	emit("VPSRLQ $5, Y11, Y13")
	emit("VPERMD 0(R11), Y12, Y12")
	emit("VPERMD 32(R11), Y13, Y13")
	emit("VPAND 64(R11), Y10, Y10")
	emit("VPAND 64(R11), Y11, Y11")
	emit("VPSRLVD Y10, Y12, Y12")
	emit("VPSRLVD Y11, Y13, Y13")
	emit("VPAND Y12, Y13, Y12")
	emit("VPTEST 96(R11), Y12")
}

func reverse(filtered bool) {
	label := "bwd"
	if filtered {
		label = "filtered"
		entry("selectPairs4", 56)
		emit("MOVQ groups+48(FP), R11")
	} else {
		entry("pairs4", 48)
	}
	path := variant{filtered: filtered}
	emit("MOVQ positive+32(FP), R8")
	emit("MOVQ negative+40(FP), R9")
	emit("MOVQ CX, DX")
	emit("DECQ DX")
	emit("SHLQ $7, DX")
	emit("ADDQ DX, R8")
	emit("SUBQ DX, R9")
	emit("LEAQ (DX)(DX*4), DX")
	emit("SHRQ $1, DX")
	emit("ADDQ DX, DI")
	emit("ADDQ DX, SI")
	raw(label + ":")
	path.multiply(prefix, running, divisor, false)
	path.multiply(diff, running, running, true)
	for i := range 10 {
		if filtered && i > 0 && i < 8 {
			continue
		}
		emit("VMOVDQU %s, Y0", centre.at(i))
		emit("VPMOVZXDQ %d(SI), Y1", 16*i)
		emit("VPSUBQ Y1, Y0, Y0")
		emit("VMOVDQU Y0, %s", bias.at(i))
	}
	for _, negative := range []bool{false, true} {
		path.negative = negative
		if !filtered {
			src, op := minusV, "VPADDQ"
			if negative {
				src, op = biasedV, "VPSUBQ"
			}
			for i := range 10 {
				emit("VMOVDQU %s, Y0", src.at(i))
				emit("VPMOVZXDQ %d(SI), Y1", 160+16*i)
				emit("%s Y1, Y0, Y0", op)
				emit("VMOVDQU Y0, %s", slope.at(i))
			}
		}
		path.multiply(slope, divisor, slope, false)
		sign := "positive"
		if negative {
			sign = "negative"
		}
		if filtered {
			preview()
			emit("JZ skip_%s", sign)
			if negative {
				emit("MOVQ CX, DX")
				emit("NEGQ DX")
				emit("BTSQ DX, 192(R11)")
			} else {
				emit("BTSQ CX, 192(R11)")
			}

			for j := range 10 {
				emit("VMOVDQU Y%d, %s", j, slope.at(j))
			}
		}
		path.multiply(slope, slope, slope, false)
		canonical(negative)
		if filtered {
			raw("skip_" + sign + ":")
		}
	}
	emit("SUBQ $320, SI")
	emit("SUBQ $320, DI")
	emit("SUBQ $128, R8")
	emit("ADDQ $128, R9")
	emit("DECQ CX")
	emit("JNZ %s", label)
	emit("VZEROUPPER")
	emit("RET")
}

func main() {
	raw("//go:build amd64 && !purego")
	raw("")
	raw(`#include "textflag.h"`)
	forward()
	reverse(false)
	reverse(true)
	if err := os.WriteFile("vector_amd64.s", out.Bytes(), 0644); err != nil {
		panic(err)
	}
}
