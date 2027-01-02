//go:build ignore

// Generate the AVX-512IFMA implementation of the same two passes as
// incremental.go. The compiled assembly is checked in for cross-builds.
package main

import (
	"bytes"
	"fmt"
	"os"
)

var out bytes.Buffer

func line(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }
func op(format string, args ...any)   { line("    "+format, args...) }
func entry(name string, size int) {
	line("")
	line("TEXT ·%s(SB), NOSPLIT, $0-%d", name, size)
	op("MOVQ points+0(FP), SI")
	op("MOVQ work+8(FP), DI")
	op("MOVQ args+16(FP), AX")
	op("MOVQ count+24(FP), CX")
	op("MOVQ $19, R10")
	op("VPBROADCASTQ R10, Z25")
	op("MOVQ $2251799813685247, R10")
	op("VPBROADCASTQ R10, Z26")
	load(0, "AX", 0)
}
func load(z int, base string, off int) {
	for i := range 5 {
		op("VMOVDQU64 %d(%s), Z%d", off+64*i, base, z+i)
	}
}
func store(z int, base string, off int) {
	for i := range 5 {
		op("VMOVDQU64 Z%d, %d(%s)", z+i, off+64*i, base)
	}
}

// One parallel pass moves the top bits of each limb into its neighbour.
// Z15..19 are temporary registers. Use full 64-bit multiplication here:
// the bits above the 52nd bit of a partial product must be retained.
func carry(src, dst int) {
	for i := range 5 {
		op("VPSRLQ $51, Z%d, Z%d", src+i, 15+i)
	}
	op("VPMULLQ Z25, Z19, Z19")
	for i := range 5 {
		op("VPANDQ Z26, Z%d, Z%d", src+i, dst+i)
	}
	for i := range 5 {
		op("VPADDQ Z%d, Z%d, Z%d", 15+(i+4)%5, dst+i, dst+i)
	}
}

// Each Z register holds the same radix-2^51 limb from eight independent
// values. Z0..4 hold the running product, Z5..9 the other operand, Z20..24
// the divisor. Z10..19 accumulate the ten columns of the double-width result.
// VPMADD52 splits at bit 52, so the high halves count twice in the next
// column. Sum all high halves first, double once and add the low halves.
//
// Operands are < 2^52. A column contains at most five of either half,
// bounding it by 15*2^52. Folding with 19 and adding the subtraction
// bias stays below 2^61. One carry leaves every limb below 2^51 + 19*1024,
// safely inside the next multiply's 52-bit input. Both output paths
// propagate any pending carries before packing.
// y=5 is the final square. Include its additive bias before the carries.
func multiply(y, dst int) { product(y, dst, false) }

// A preview only needs folded columns 0 and 4. Keep both halves of
// each selected column, using the same operations as the full square.
func product(y, dst int, preview bool) {
	use := func(reg int) bool { return !preview || reg == 10 || reg == 14 || reg == 15 || reg == 19 }
	for i := 10; i < 20; i++ {
		if use(i) {
			op("VPXORD Z%d, Z%d, Z%d", i, i, i)
		}
	}
	for _, part := range []string{"H", "L"} {
		high := 0
		if part == "H" {
			high = 1
		}
		for i := range 5 {
			for j := range 5 {
				if y == 5 && j <= i {
					continue
				}
				if use(10 + i + j + high) {
					op("VPMADD52%sUQ Z%d, Z%d, Z%d", part, y+j, 5+i, 10+i+j+high)
				}
			}
		}
		if high != 0 {
			first, limit := 11, 20
			if y == 5 {
				first, limit = 12, 19
			}
			for i := first; i < limit; i++ {
				if use(i) {
					op("VPADDQ Z%d, Z%d, Z%d", i, i, i)
				}
			}
		}
	}
	if y == 5 {
		// For a square the triangular cross terms occur twice. Add the high
		// diagonal halves before doubling, then add the low diagonals.
		for i := range 5 {
			if use(11 + 2*i) {
				op("VPMADD52HUQ Z%d, Z%d, Z%d", 5+i, 5+i, 11+2*i)
			}
		}
		for i := 11; i < 20; i++ {
			if use(i) {
				op("VPADDQ Z%d, Z%d, Z%d", i, i, i)
			}
		}
		for i := range 5 {
			if use(10 + 2*i) {
				op("VPMADD52LUQ Z%d, Z%d, Z%d", 5+i, 5+i, 10+2*i)
			}
		}
	}
	for i := range 5 {
		if use(15 + i) {
			op("VPMULLQ Z25, Z%d, Z%d", 15+i, 15+i)
		}
	}
	if y == 5 {
		for i := range 5 {
			if use(10 + i) {
				op("VPADDQ Z%d, Z%d, Z%d", 27+i, 10+i, 10+i)
			}
		}
	}
	for i := range 5 {
		if use(10 + i) {
			op("VPADDQ Z%d, Z%d, Z%d", 15+i, 10+i, 10+i)
		}
	}
	if !preview {
		carry(10, dst)
	}
}

// The weakly reduced value is < 2p. The carry out of value+19 is one
// exactly when value >= p. Add 19 times that carry, then truncate at
// bit 255. This also handles a carry chain through all five limbs.
func output(negative bool) {
	op("VPADDQ Z25, Z5, Z10")
	for i := range 5 {
		op("VPSRLQ $51, Z10, Z10")
		if i != 4 {
			op("VPADDQ Z%d, Z10, Z10", 6+i)
		}
	}
	op("VPMADD52LUQ Z25, Z10, Z5")
	for i := 5; i < 9; i++ {
		op("VPSRLQ $51, Z%d, Z10", i)
		op("VPANDQ Z26, Z%d, Z%d", i, i)
		op("VPADDQ Z10, Z%d, Z%d", i+1, i+1)
	}
	op("VPANDQ Z26, Z9, Z9")
	for i := range 4 {
		op("VPSLLQ $%d, Z%d, Z10", 51-13*i, 6+i)
		if i > 0 {
			op("VPSRLQ $%d, Z%d, Z%d", 13*i, 5+i, 5+i)
		}
		op("VPORQ Z10, Z%d, Z%d", 5+i, 5+i)
	}
	// Transpose an 8x4 matrix of words. Write pairs of contiguous keys,
	// reversing the lane order for the public positions below the centre.
	for _, i := range []int{0, 2} {
		op("VPUNPCKLQDQ Z%d, Z%d, Z%d", 6+i, 5+i, 10+i)
		op("VPUNPCKHQDQ Z%d, Z%d, Z%d", 6+i, 5+i, 11+i)
	}
	for half, sel := range []int{0x44, 0xee} {
		op("VSHUFI64X2 $%d, Z12, Z10, Z14", sel)
		op("VSHUFI64X2 $%d, Z13, Z11, Z15", sel)
		for within, pick := range []int{0x88, 0xdd} {
			n := half*2 + within
			if negative {
				op("VSHUFI64X2 $%d, Z14, Z15, Z16", pick)
				op("VMOVDQU64 Z16, %d(R9)", (3-n)*64)
			} else {
				op("VSHUFI64X2 $%d, Z15, Z14, Z16", pick)
				op("VMOVDQU64 Z16, %d(R8)", n*64)
			}
		}
	}
}

func forward() {
	entry("products8", 32)
	line("forward8:")
	load(5, "SI", 0)
	for i := range 5 {
		op("VPADDQ %d(AX), Z%d, Z%d", 320+64*i, 5+i, 5+i)
	}
	carry(5, 5)
	store(5, "DI", 0)
	store(0, "DI", 320)
	multiply(0, 0)
	op("ADDQ $640, SI")
	op("ADDQ $640, DI")
	op("DECQ CX")
	op("JNZ forward8")
	store(0, "AX", 0)
	op("VZEROUPPER")
	op("RET")
}

// The omitted middle columns are multiples of 2^51. Since each is
// below 2^61, together they are less than 2^215. After the high
// carry, the only possible correction to the low bytes is +19.
func preview8(negative bool) {
	name := "pos"
	if negative {
		name = "neg"
	}
	op("TESTQ R11,R11")
	op("JE full8_%s", name)
	product(5, 5, true)
	op("VPSRLQ $51,Z14,Z14")
	op("VPMADD52LUQ Z25,Z14,Z10")
	// Two 256-bit bitmaps, indexed by the first two bytes. The table
	// index uses three bits. VPERMD on ZMM consumes four bits,
	// so broadcast each eight-word table into both halves of a ZMM.
	op("VPSRLQ $8,Z10,Z11")
	op("VPSRLQ $5,Z10,Z12")
	op("VPSRLQ $5,Z11,Z13")
	op("VBROADCASTI64X4 0(R11),Z14")
	op("VBROADCASTI64X4 32(R11),Z15")
	op("VPBROADCASTQ 64(R11),Z16")
	op("VPBROADCASTQ 96(R11),Z17")
	op("VPERMD Z14,Z12,Z12")
	op("VPERMD Z15,Z13,Z13")
	op("VPANDQ Z16,Z10,Z10")
	op("VPANDQ Z16,Z11,Z11")
	op("VPSRLVD Z10,Z12,Z12")
	op("VPSRLVD Z11,Z13,Z13")
	op("VPANDQ Z12,Z13,Z12")
	op("VPTESTMQ Z17,Z12,K1")
	op("KORTESTW K1,K1")
	op("JZ skip8_%s", name)
	if negative {
		op("MOVQ CX,DX")
		op("NEGQ DX")
		op("BTSQ DX,192(R11)")
	} else {
		op("BTSQ CX,192(R11)")
	}
	line("full8_%s:", name)
}
func reverse() {
	entry("pairs8", 56)
	op("MOVQ groups+48(FP), R11")
	op("MOVQ positive+32(FP), R8")
	op("MOVQ negative+40(FP), R9")
	op("MOVQ CX, DX")
	op("DECQ DX")
	op("SHLQ $8, DX")
	op("ADDQ DX, R8")
	op("SUBQ DX, R9")
	op("LEAQ (DX)(DX*4), DX")
	op("SHRQ $1, DX")
	op("ADDQ DX, DI")
	op("ADDQ DX, SI")
	line("reverse8:")
	load(5, "DI", 320)
	multiply(0, 20)
	load(5, "DI", 0)
	multiply(0, 0)
	load(27, "AX", 320)
	for i := range 5 {
		op("VPSUBQ %d(SI), Z%d, Z%d", 64*i, 27+i, 27+i)
	}
	for _, negative := range []bool{false, true} {
		off, operation := 640, "VPADDQ"
		if negative {
			off, operation = 960, "VPSUBQ"
		}
		load(5, "AX", off)
		for i := range 5 {
			op("%s %d(SI), Z%d, Z%d", operation, 320+64*i, 5+i, 5+i)
		}
		if negative {
			carry(5, 5)
		}
		multiply(20, 5)
		preview8(negative)
		multiply(5, 5)
		output(negative)
		if negative {
			line("skip8_neg:")
		} else {
			line("skip8_pos:")
		}
	}
	op("SUBQ $640, SI")
	op("SUBQ $640, DI")
	op("SUBQ $256, R8")
	op("ADDQ $256, R9")
	op("DECQ CX")
	op("JNZ reverse8")
	op("VZEROUPPER")
	op("RET")
}
func main() {
	line("// Code generated by genifma.go. DO NOT EDIT.")
	line("//go:build amd64 && !purego")
	line("")
	line(`#include "textflag.h"`)
	forward()
	reverse()
	if err := os.WriteFile("ifma_amd64.s", out.Bytes(), 0644); err != nil {
		panic(err)
	}
}
