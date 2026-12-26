//go:build amd64 && !purego

#include "textflag.h"

// SHA-256 block compression using the x86 SHA extensions (SHA-NI).
// Legacy SSE encodings are used (MOVO/MOVOU/PSHUFB/PADDL/... rather than
// VEX forms), so no AVX OS state is required; callers must have verified
// SSSE3, SSE4.1 and SHA via sha256DetectSHANI.
//
// func sha256BlocksSHANI(h *[8]uint32, p []byte)
//
// State register layout used by SHA256RNDS2: X1 = A,B,E,F and X2 = C,D,G,H
// in the instruction's lane order; X0 holds the two round constants/K+W
// values for the current pair of rounds. X3..X6 hold the rolling 16-byte
// message schedule windows m0..m3, X7 is scratch, X8 the byte-swap mask,
// X9/X10 save the incoming state and X11 stages the K constants.
TEXT ·sha256BlocksSHANI(SB), NOSPLIT, $0-32
	MOVQ h+0(FP), DI
	MOVQ p_base+8(FP), SI
	MOVQ p_len+16(FP), DX
	SHRQ $6, DX
	JZ   shani_done
	SHLQ $6, DX
	ADDQ SI, DX

	// Load the eight state words and rearrange for SHA256RNDS2.
	MOVOU (DI), X1
	MOVOU 16(DI), X2
	PSHUFD $0xb1, X1, X1
	PSHUFD $0x1b, X2, X2
	MOVO X1, X7
	PALIGNR $0x08, X2, X1
	PBLENDW $0xf0, X7, X2
	MOVOU shaniFlipMask<>+0(SB), X8
	LEAQ shaniK<>(SB), AX

shani_loop:
	MOVO X1, X9
	MOVO X2, X10

	// Rounds 0-3.
	MOVOU 0(SI), X0
	PSHUFB X8, X0
	MOVO X0, X3
	MOVOU 0(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1

	// Rounds 4-7.
	MOVOU 16(SI), X0
	PSHUFB X8, X0
	MOVO X0, X4
	MOVOU 16(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X4, X3

	// Rounds 8-11.
	MOVOU 32(SI), X0
	PSHUFB X8, X0
	MOVO X0, X5
	MOVOU 32(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X5, X4

	// Rounds 12-15.
	MOVOU 48(SI), X0
	PSHUFB X8, X0
	MOVO X0, X6
	MOVOU 48(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X6, X7
	PALIGNR $0x04, X5, X7
	PADDL X7, X3
	SHA256MSG2 X6, X3
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X6, X5

	// Rounds 16-19.
	MOVO X3, X0
	MOVOU 64(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X3, X7
	PALIGNR $0x04, X6, X7
	PADDL X7, X4
	SHA256MSG2 X3, X4
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X3, X6

	// Rounds 20-23.
	MOVO X4, X0
	MOVOU 80(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X4, X7
	PALIGNR $0x04, X3, X7
	PADDL X7, X5
	SHA256MSG2 X4, X5
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X4, X3

	// Rounds 24-27.
	MOVO X5, X0
	MOVOU 96(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X5, X7
	PALIGNR $0x04, X4, X7
	PADDL X7, X6
	SHA256MSG2 X5, X6
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X5, X4

	// Rounds 28-31.
	MOVO X6, X0
	MOVOU 112(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X6, X7
	PALIGNR $0x04, X5, X7
	PADDL X7, X3
	SHA256MSG2 X6, X3
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X6, X5

	// Rounds 32-35.
	MOVO X3, X0
	MOVOU 128(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X3, X7
	PALIGNR $0x04, X6, X7
	PADDL X7, X4
	SHA256MSG2 X3, X4
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X3, X6

	// Rounds 36-39.
	MOVO X4, X0
	MOVOU 144(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X4, X7
	PALIGNR $0x04, X3, X7
	PADDL X7, X5
	SHA256MSG2 X4, X5
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X4, X3

	// Rounds 40-43.
	MOVO X5, X0
	MOVOU 160(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X5, X7
	PALIGNR $0x04, X4, X7
	PADDL X7, X6
	SHA256MSG2 X5, X6
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X5, X4

	// Rounds 44-47.
	MOVO X6, X0
	MOVOU 176(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X6, X7
	PALIGNR $0x04, X5, X7
	PADDL X7, X3
	SHA256MSG2 X6, X3
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X6, X5

	// Rounds 48-51.
	MOVO X3, X0
	MOVOU 192(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X3, X7
	PALIGNR $0x04, X6, X7
	PADDL X7, X4
	SHA256MSG2 X3, X4
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X3, X6

	// Rounds 52-55.
	MOVO X4, X0
	MOVOU 208(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X4, X7
	PALIGNR $0x04, X3, X7
	PADDL X7, X5
	SHA256MSG2 X4, X5
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1
	SHA256MSG1 X4, X3

	// Rounds 56-59.
	MOVO X5, X0
	MOVOU 224(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	MOVO X5, X7
	PALIGNR $0x04, X4, X7
	PADDL X7, X6
	SHA256MSG2 X5, X6
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1

	// Rounds 60-63 reuse m3 and the last four constants.
	MOVO X6, X0
	MOVOU 240(AX), X11
	PADDL X11, X0
	SHA256RNDS2 X0, X1, X2
	PSHUFD $0x0e, X0, X0
	SHA256RNDS2 X0, X2, X1

	// Feed forward and advance to the next block.
	PADDL X9, X1
	PADDL X10, X2
	ADDQ $64, SI
	CMPQ SI, DX
	JNE  shani_loop

	// Convert the state back to A..H order and store.
	PSHUFD $0x1b, X1, X1
	PSHUFD $0xb1, X2, X2
	MOVO X1, X7
	PBLENDW $0xf0, X2, X1
	PALIGNR $0x08, X7, X2
	MOVOU X1, (DI)
	MOVOU X2, 16(DI)
shani_done:
	RET

// func sha256DetectSHANI() bool
//
// Reports whether the CPU advertises SSSE3, SSE4.1 and the SHA extensions
// (CPUID leaf 7, EBX bit 29). CPUID clobbers AX/BX/CX/DX, which is fine for
// this leaf ABI0 helper.
TEXT ·sha256DetectSHANI(SB), NOSPLIT, $0-1
	XORL AX, AX
	CPUID
	CMPL AX, $7
	JB   shani_detect_no
	MOVL $1, AX
	XORL CX, CX
	CPUID
	// Require SSSE3 (ECX bit 9) and SSE4.1 (ECX bit 19).
	ANDL $0x00080200, CX
	CMPL CX, $0x00080200
	JNE  shani_detect_no
	MOVL $7, AX
	XORL CX, CX
	CPUID
	// Require SHA (leaf 7, EBX bit 29).
	TESTL $0x20000000, BX
	JZ   shani_detect_no
	MOVB $1, ret+0(FP)
	RET
shani_detect_no:
	MOVB $0, ret+0(FP)
	RET

// Round constants K[0..63], four little-endian uint32 words per 16-byte
// chunk so a single MOVOU + PADDL supplies a pair of SHA256RNDS2 calls.
DATA shaniK<>+0(SB)/8, $0x71374491428a2f98
DATA shaniK<>+8(SB)/8, $0xe9b5dba5b5c0fbcf
DATA shaniK<>+16(SB)/8, $0x59f111f13956c25b
DATA shaniK<>+24(SB)/8, $0xab1c5ed5923f82a4
DATA shaniK<>+32(SB)/8, $0x12835b01d807aa98
DATA shaniK<>+40(SB)/8, $0x550c7dc3243185be
DATA shaniK<>+48(SB)/8, $0x80deb1fe72be5d74
DATA shaniK<>+56(SB)/8, $0xc19bf1749bdc06a7
DATA shaniK<>+64(SB)/8, $0xefbe4786e49b69c1
DATA shaniK<>+72(SB)/8, $0x240ca1cc0fc19dc6
DATA shaniK<>+80(SB)/8, $0x4a7484aa2de92c6f
DATA shaniK<>+88(SB)/8, $0x76f988da5cb0a9dc
DATA shaniK<>+96(SB)/8, $0xa831c66d983e5152
DATA shaniK<>+104(SB)/8, $0xbf597fc7b00327c8
DATA shaniK<>+112(SB)/8, $0xd5a79147c6e00bf3
DATA shaniK<>+120(SB)/8, $0x1429296706ca6351
DATA shaniK<>+128(SB)/8, $0x2e1b213827b70a85
DATA shaniK<>+136(SB)/8, $0x53380d134d2c6dfc
DATA shaniK<>+144(SB)/8, $0x766a0abb650a7354
DATA shaniK<>+152(SB)/8, $0x92722c8581c2c92e
DATA shaniK<>+160(SB)/8, $0xa81a664ba2bfe8a1
DATA shaniK<>+168(SB)/8, $0xc76c51a3c24b8b70
DATA shaniK<>+176(SB)/8, $0xd6990624d192e819
DATA shaniK<>+184(SB)/8, $0x106aa070f40e3585
DATA shaniK<>+192(SB)/8, $0x1e376c0819a4c116
DATA shaniK<>+200(SB)/8, $0x34b0bcb52748774c
DATA shaniK<>+208(SB)/8, $0x4ed8aa4a391c0cb3
DATA shaniK<>+216(SB)/8, $0x682e6ff35b9cca4f
DATA shaniK<>+224(SB)/8, $0x78a5636f748f82ee
DATA shaniK<>+232(SB)/8, $0x8cc7020884c87814
DATA shaniK<>+240(SB)/8, $0xa4506ceb90befffa
DATA shaniK<>+248(SB)/8, $0xc67178f2bef9a3f7
GLOBL shaniK<>(SB), RODATA|NOPTR, $256

// Byte-swap mask: reverses the four bytes of every 32-bit lane (PSHUFB).
DATA shaniFlipMask<>+0(SB)/8, $0x0405060700010203
DATA shaniFlipMask<>+8(SB)/8, $0x0c0d0e0f08090a0b
GLOBL shaniFlipMask<>(SB), RODATA|NOPTR, $16
