// Derived from Cloudflare CIRCL v1.6.5, math/fp25519/fp_amd64.h.
// Copyright (c) 2019 Cloudflare. See THIRD-PARTY.txt.
//
// The BMI2 paths use MULX. BMI2 alone uses a single carry flag, while
// BMI2+ADX keeps CIRCL's parallel carry chains. Both pass the low half
// in 0..31(SP) and the upper half in R12-R15 to the reducer. Inputs
// may alias the destination, but must be outside this scratch space.
// Multiplication writes z. Squaring passes R8-R11 to subRegister.

#define storeResult(z) \
    MOVQ R8, 0+z; \
    MOVQ R9, 8+z; \
    MOVQ R10, 16+z; \
    MOVQ R11, 24+z;

#define reduceBMI \
    MOVL $38, DX; \
    MULXQ R12, R8, R9; \
    MULXQ R13, AX, R10; \
    ADDQ AX, R9; \
    MULXQ R14, AX, R11; \
    ADCQ AX, R10; \
    MULXQ R15, AX, R12; \
    ADCQ AX, R11; \
    ADCQ $0, R12; \
    ADDQ 0(SP), R8; \
    ADCQ 8(SP), R9; \
    ADCQ 16(SP), R10; \
    ADCQ 24(SP), R11; \
    ADCQ $0, R12; \
    IMULQ DX, R12; \
    ADDQ R12, R8; \
    ADCQ $0, R9; \
    ADCQ $0, R10; \
    ADCQ $0, R11; \
    MOVL $0, AX; \
    CMOVQCS DX, AX; \
    ADDQ AX, R8;

#define mulBMI(z,x,y) \
    MOVQ 0+y, DX; \
    MULXQ 0+x, AX, R8; \
    MOVQ AX, 0(SP); \
    MULXQ 8+x, AX, R9; \
    ADDQ AX, R8; \
    MULXQ 16+x, AX, R10; \
    ADCQ AX, R9; \
    MULXQ 24+x, AX, R11; \
    ADCQ AX, R10; \
    ADCQ $0, R11; \
    MOVQ 8+y, DX; \
    MULXQ 0+x, AX, R12; \
    ADDQ AX, R8; \
    MOVQ R8, 8(SP); \
    MULXQ 8+x, AX, R13; \
    ADCQ AX, R12; \
    MULXQ 16+x, AX, R14; \
    ADCQ AX, R13; \
    MULXQ 24+x, AX, R15; \
    ADCQ AX, R14; \
    ADCQ $0, R15; \
    ADDQ R9, R12; \
    ADCQ R10, R13; \
    ADCQ R11, R14; \
    ADCQ $0, R15; \
    MOVQ 16+y, DX; \
    MULXQ 0+x, AX, R8; \
    ADDQ AX, R12; \
    MOVQ R12, 16(SP); \
    MULXQ 8+x, AX, R9; \
    ADCQ AX, R8; \
    MULXQ 16+x, AX, R10; \
    ADCQ AX, R9; \
    MULXQ 24+x, AX, R11; \
    ADCQ AX, R10; \
    ADCQ $0, R11; \
    ADDQ R13, R8; \
    ADCQ R14, R9; \
    ADCQ R15, R10; \
    ADCQ $0, R11; \
    MOVQ 24+y, DX; \
    MULXQ 0+x, AX, R12; \
    ADDQ AX, R8; \
    MOVQ R8, 24(SP); \
    MULXQ 8+x, AX, R13; \
    ADCQ AX, R12; \
    MULXQ 16+x, AX, R14; \
    ADCQ AX, R13; \
    MULXQ 24+x, AX, R15; \
    ADCQ AX, R14; \
    ADCQ $0, R15; \
    ADDQ R9, R12; \
    ADCQ R10, R13; \
    ADCQ R11, R14; \
    ADCQ $0, R15; \
    reduceBMI; storeResult(z);

#define sqrBMI(x) \
    MOVQ 0+x, DX; \
    MULXQ 8+x, R9, R15; \
    MULXQ 16+x, R10, R11; \
    ADDQ R15, R10; \
    MULXQ 24+x, AX, CX; \
    ADCQ AX, R11; \
    MOVQ 24+x, DX; \
    MULXQ 8+x, R12, R13; \
    ADCQ CX, R12; \
    MULXQ 16+x, AX, R14; \
    ADCQ AX, R13; \
    MOVQ 8+x, DX; \
    ADCQ $0, R14; \
    MULXQ 16+x, AX, CX; \
    MOVL $0, R15; \
    ADCQ $0, R15; \
    ADDQ AX, R11; \
    ADCQ CX, R12; \
    ADCQ $0, R13; \
    ADCQ $0, R14; \
    ADCQ $0, R15; \
    ADDQ R9, R9; \
    ADCQ R10, R10; \
    ADCQ R11, R11; \
    ADCQ R12, R12; \
    ADCQ R13, R13; \
    ADCQ R14, R14; \
    ADCQ R15, R15; \
    MOVQ 0+x, DX; \
    MULXQ DX, AX, CX; \
    MOVQ AX, 0(SP); \
    ADDQ CX, R9; \
    MOVQ R9, 8(SP); \
    MOVQ 8+x, DX; \
    MULXQ DX, AX, CX; \
    ADCQ AX, R10; \
    MOVQ R10, 16(SP); \
    ADCQ CX, R11; \
    MOVQ R11, 24(SP); \
    MOVQ 16+x, DX; \
    MULXQ DX, AX, CX; \
    ADCQ AX, R12; \
    ADCQ CX, R13; \
    MOVQ 24+x, DX; \
    MULXQ DX, AX, CX; \
    ADCQ AX, R14; \
    ADCQ CX, R15; \
    reduceBMI;

// CIRCL reduceFromDoubleAdx, consuming each upper word before reuse.
#define reduceADX \
    MOVL $38, DX; \
    MULXQ R12, R8, R10; \
    XORL AX, AX; \
    ADOXQ 0(SP), R8; \
    MULXQ R13, R9, R11; \
    ADCXQ R10, R9; \
    ADOXQ 8(SP), R9; \
    MULXQ R14, R10, R13; \
    ADCXQ R11, R10; \
    ADOXQ 16(SP), R10; \
    MULXQ R15, R11, R12; \
    ADCXQ R13, R11; \
    ADOXQ 24(SP), R11; \
    ADCXQ AX, R12; \
    ADOXQ AX, R12; \
    IMULQ DX, R12; \
    ADCXQ R12, R8; \
    ADCXQ AX, R9; \
    ADCXQ AX, R10; \
    ADCXQ AX, R11; \
    MOVL $0, R12; \
    CMOVQCS DX, R12; \
    ADDQ R12, R8;

#define mulADX(z,x,y) \
    MOVQ 0+y, DX; \
    XORL AX, AX; \
    MULXQ 0+x, AX, R8; \
    MOVQ AX, 0(SP); \
    MULXQ 8+x, AX, R9; \
    ADCXQ AX, R8; \
    MULXQ 16+x, AX, R10; \
    ADCXQ AX, R9; \
    MULXQ 24+x, AX, R11; \
    ADCXQ AX, R10; \
    MOVL $0, AX; \
    ADCXQ AX, R11; \
    MOVQ 8+y, DX; \
    XORL AX, AX; \
    MULXQ 0+x, AX, R12; \
    ADCXQ R8, AX; \
    MOVQ AX, 8(SP); \
    MULXQ 8+x, AX, R13; \
    ADCXQ R9, R12; \
    ADOXQ AX, R12; \
    MULXQ 16+x, AX, R14; \
    ADCXQ R10, R13; \
    ADOXQ AX, R13; \
    MULXQ 24+x, AX, R15; \
    ADCXQ R11, R14; \
    ADOXQ AX, R14; \
    MOVL $0, AX; \
    ADCXQ AX, R15; \
    ADOXQ AX, R15; \
    MOVQ 16+y, DX; \
    XORL AX, AX; \
    MULXQ 0+x, AX, R8; \
    ADCXQ R12, AX; \
    MOVQ AX, 16(SP); \
    MULXQ 8+x, AX, R9; \
    ADCXQ R13, R8; \
    ADOXQ AX, R8; \
    MULXQ 16+x, AX, R10; \
    ADCXQ R14, R9; \
    ADOXQ AX, R9; \
    MULXQ 24+x, AX, R11; \
    ADCXQ R15, R10; \
    ADOXQ AX, R10; \
    MOVL $0, AX; \
    ADCXQ AX, R11; \
    ADOXQ AX, R11; \
    MOVQ 24+y, DX; \
    XORL AX, AX; \
    MULXQ 0+x, AX, R12; \
    ADCXQ R8, AX; \
    MOVQ AX, 24(SP); \
    MULXQ 8+x, AX, R13; \
    ADCXQ R9, R12; \
    ADOXQ AX, R12; \
    MULXQ 16+x, AX, R14; \
    ADCXQ R10, R13; \
    ADOXQ AX, R13; \
    MULXQ 24+x, AX, R15; \
    ADCXQ R11, R14; \
    ADOXQ AX, R14; \
    MOVL $0, AX; \
    ADCXQ AX, R15; \
    ADOXQ AX, R15; \
    reduceADX; \
    storeResult(z);

// Rotate R8-R15 by one so that the high half ends in R12-R15.
#define sqrADX(x) \
    MOVQ 0+x, DX; \
    MULXQ 8+x, R9, R15; \
    XORL R8, R8; \
    MULXQ 16+x, R10, R11; \
    ADCXQ R15, R10; \
    MULXQ 24+x, AX, CX; \
    ADCXQ AX, R11; \
    MOVQ 24+x, DX; \
    MULXQ 8+x, R12, R13; \
    ADCXQ CX, R12; \
    MULXQ 16+x, AX, R14; \
    ADCXQ AX, R13; \
    MOVQ 8+x, DX; \
    ADCXQ R8, R14; \
    MULXQ 16+x, AX, CX; \
    MOVL $0, R15; \
    ADCXQ R8, R15; \
    XORL R8, R8; \
    ADOXQ AX, R11; \
    ADCXQ R9, R9; \
    ADOXQ CX, R12; \
    ADCXQ R10, R10; \
    ADOXQ R8, R13; \
    ADCXQ R11, R11; \
    ADOXQ R8, R14; \
    ADCXQ R12, R12; \
    ADOXQ R8, R15; \
    ADCXQ R13, R13; \
    ADCXQ R14, R14; \
    ADCXQ R15, R15; \
    MOVQ 0+x, DX; \
    MULXQ DX, AX, CX; \
    MOVQ AX, 0(SP); \
    ADDQ CX, R9; \
    MOVQ R9, 8(SP); \
    MOVQ 8+x, DX; \
    MULXQ DX, AX, CX; \
    ADCQ AX, R10; \
    MOVQ R10, 16(SP); \
    ADCQ CX, R11; \
    MOVQ R11, 24(SP); \
    MOVQ 16+x, DX; \
    MULXQ DX, AX, CX; \
    ADCQ AX, R12; \
    ADCQ CX, R13; \
    MOVQ 24+x, DX; \
    MULXQ DX, AX, CX; \
    ADCQ AX, R14; \
    ADCQ CX, R15; \
    reduceADX;
