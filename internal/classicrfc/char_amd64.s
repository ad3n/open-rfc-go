// SPDX-License-Identifier: Apache-2.0
//go:build !purego && !race && !msan && !asan

#include "textflag.h"

TEXT ·putAbapASCIIPrefix(SB), NOSPLIT, $0-48
	MOVQ dst_base+0(FP), DI
	MOVQ text_base+24(FP), SI
	MOVQ text_len+32(FP), CX
	XORPS X2, X2

vectors:
	CMPQ CX, $16
	JB half_vector
	MOVOU (SI), X0
	PMOVMSKB X0, AX
	TESTL AX, AX
	JNZ done
	MOVOU X0, X1
	PUNPCKLBW X2, X0
	PUNPCKHBW X2, X1
	MOVOU X0, (DI)
	MOVOU X1, 16(DI)
	ADDQ $16, SI
	ADDQ $32, DI
	SUBQ $16, CX
	JMP vectors

half_vector:
	CMPQ CX, $8
	JB tail
	MOVQ (SI), X0
	PMOVMSKB X0, AX
	TESTL AX, AX
	JNZ done
	PUNPCKLBW X2, X0
	MOVOU X0, (DI)
	ADDQ $8, SI
	ADDQ $16, DI
	SUBQ $8, CX

tail:
	TESTQ CX, CX
	JE padding
	MOVBLZX (SI), AX
	TESTB $0x80, AL
	JNZ done
	MOVW AX, (DI)
	INCQ SI
	ADDQ $2, DI
	DECQ CX
	JMP tail

padding:
	MOVQ dst_len+8(FP), DX
	MOVQ text_len+32(FP), AX
	LEAQ (AX)(AX*1), AX
	SUBQ AX, DX
	JE done
	MOVL $0x00200020, AX
	MOVD AX, X0
	PSHUFL $0, X0, X0

pad_vectors:
	CMPQ DX, $16
	JB pad_tail
	MOVOU X0, (DI)
	ADDQ $16, DI
	SUBQ $16, DX
	JMP pad_vectors

pad_tail:
	TESTQ DX, DX
	JE done
	MOVW $0x20, (DI)
	ADDQ $2, DI
	SUBQ $2, DX
	JMP pad_tail

done:
	MOVQ text_len+32(FP), AX
	SUBQ CX, AX
	MOVQ AX, processed+40(FP)
	RET
