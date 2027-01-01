//go:build amd64 && !purego

// fp_amd64.h is unchanged from Cloudflare CIRCL v1.6.5, math/fp25519.
// The macro calls follow fp_amd64.s. Keep the header and Go dependency in
// sync. No arithmetic or feature detection is shared with the web build.
// Copyright (c) 2019 Cloudflare. See THIRD-PARTY.txt.
#include "textflag.h"
#include "fp_amd64.h"

// modpAmd64 from CIRCL with separate source and output (DI).
#define canonical(src) \
    MOVQ   0+src,  R8; \
    MOVQ  8+src,  R9; \
    MOVQ 16+src, R10; \
    MOVQ 24+src, R11; \
    MOVL $19, AX; \
    MOVL $38, CX; \
    BTRQ $63, R11; \
    CMOVLCC AX, CX; \
    ADDQ CX,  R8; \
    ADCQ $0,  R9; \
    ADCQ $0, R10; \
    ADCQ $0, R11; \
    MOVL     $0,  CX; \
    CMOVLPL  AX,  CX; \
    BTRQ    $63, R11; \
    SUBQ CX,  R8; \
    MOVQ  R8,   (DI); \
    SBBQ $0,  R9; \
    MOVQ  R9,  8(DI); \
    SBBQ $0, R10; \
    MOVQ R10, 16(DI); \
    SBBQ $0, R11; \
    MOVQ R11, 24(DI);

#define mulBase(out,x,y) integerMulLeg(0(SP),x,y) reduceFromDoubleLeg(out,0(SP))
#define sqrBase(out,x) integerSqrLeg(0(SP),x) reduceFromDoubleLeg(out,0(SP))
#define mulADX(out,x,y) integerMulAdx(0(SP),x,y) reduceFromDoubleAdx(out,0(SP))
#define sqrADX(out,x) integerSqrAdx(0(SP),x) reduceFromDoubleAdx(out,0(SP))

// The first 64 bytes of each frame are CIRCL's double-width temporary.
// BX indexes the 32-byte scratch elements. Each point has two elements.
// SI and DI hold input/output addresses, all other scratch registers
// belong to the CIRCL macros. Both loops are leaf functions (Go ABI0).
#define inv 64(SP)
#define divisor 96(SP)
#define sumAP 128(SP)
#define slope 160(SP)
#define u 192(SP)
#define sum 224(SP)
#define negV 256(SP)

// Mirrors finishPairsGo. Store both canonical public keys directly at
// centre +/- (BX+32). The largest supported block takes 2047 iterations.
#define loop(label,add,mul,sqr) \
    label: MOVQ products+16(FP), DI; \
    mul(divisor,inv,0(DI)(BX*1)); \
    MOVQ diffs+8(FP), DI; \
    mul(inv,inv,0(DI)(BX*1)); \
    MOVQ points+0(FP), SI; \
    LEAQ (SI)(BX*2), SI; \
    add(sumAP,sum,0(SI)); \
    add(slope,negV,32(SI)); \
    mul(slope,slope,divisor); \
    sqr(u,slope); \
    subtraction(u,u,sumAP); \
    MOVQ centre+48(FP), DI; \
    LEAQ 32(DI)(BX*1), DI; \
    canonical(u); \
    subtraction(slope,negV,32(SI)); \
    mul(slope,slope,divisor); \
    sqr(u,slope); \
    subtraction(u,u,sumAP); \
    MOVQ centre+48(FP), DI; \
    SUBQ BX, DI; \
    SUBQ $32, DI; \
    canonical(u); \
    SUBQ $32, BX; \
    JGE label; \
    RET;

TEXT ·pairsAMD64(SB), NOSPLIT, $288-65
    MOVQ count+56(FP), BX
    DECQ BX
    SHLQ $5, BX
    MOVQ invPtr+24(FP), DI
    MOVOU (DI), X0
    MOVOU 16(DI), X1
    MOVOU X0, 64(SP)
    MOVOU X1, 80(SP)
    MOVQ sumA+32(FP), DI
    MOVOU (DI), X0
    MOVOU 16(DI), X1
    MOVOU X0, 224(SP)
    MOVOU X1, 240(SP)
    MOVQ minusV+40(FP), DI
    MOVOU (DI), X0
    MOVOU 16(DI), X1
    MOVOU X0, 256(SP)
    MOVOU X1, 272(SP)
    CMPB adx+64(FP), $0
    JE base
    loop(nextADX, additionAdx, mulADX, sqrADX)
base:
    loop(nextBase, additionLeg, mulBase, sqrBase)

// Mirrors startProductsGo. Local storage contains the running product
// at 64(SP), centre u at 96(SP), and the end byte offset at 128(SP).
#define forward(label,mul) \
    label: MOVQ diffs+8(FP), DI; \
    subtraction(0(DI)(BX*1),0(SI)(BX*2),96(SP)); \
    MOVQ products+16(FP), DI; \
    MOVOU 64(SP), X0; \
    MOVOU 80(SP), X1; \
    MOVOU X0, 0(DI)(BX*1); \
    MOVOU X1, 16(DI)(BX*1); \
    MOVQ diffs+8(FP), DI; \
    mul(64(SP),64(SP),0(DI)(BX*1)); \
    ADDQ $32, BX; \
    CMPQ BX, 128(SP); \
    JL label; \
    JMP done;

TEXT ·productsAMD64(SB), NOSPLIT, $136-49
    MOVQ count+40(FP), BX
    SHLQ $5, BX
    MOVQ BX, 128(SP)
    XORQ BX, BX
    MOVQ invPtr+24(FP), DI
    MOVOU (DI), X0
    MOVOU 16(DI), X1
    MOVOU X0, 64(SP)
    MOVOU X1, 80(SP)
    MOVQ cu+32(FP), DI
    MOVOU (DI), X0
    MOVOU 16(DI), X1
    MOVOU X0, 96(SP)
    MOVOU X1, 112(SP)
    MOVQ points+0(FP), SI
    CMPB adx+48(FP), $0
    JE forwardBase
    forward(loopADX, mulADX)
forwardBase:
    forward(loopBase, mulBase)
done:
    MOVQ invPtr+24(FP), DI
    MOVOU 64(SP), X0
    MOVOU 80(SP), X1
    MOVOU X0, (DI)
    MOVOU X1, 16(DI)
    RET
