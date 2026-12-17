// Copyright (c) 2018-2026 The TinyGo Authors. All rights reserved.
// Changes Copyright (c) 2026, Wieo AB.
// SPDX-License-Identifier: BSD-3-Clause

// Copied from TinyGo 0.45.0 (BSD-3-Clause, licence in NOTICE) for the
// ESP32-S31 port, with one change: with the F extension (__riscv_flen, our
// ilp32f target) the callee-saved float registers fs0-fs11 are switched
// too. They sit below the integer registers in the frame; see
// task_stack_tinygoriscv_hardfloat.go for the matching Go struct.

#ifdef __riscv_flen
#if __riscv_flen != 32
#error "only single-precision float registers (F, not D) are switched"
#endif
#define FFRAME 48
#else
#define FFRAME 0
#endif

//go:build tinygo

#if __riscv_xlen == 64
#define REGSIZE 8
#define SREG sd
#define LREG ld
#else
#define REGSIZE 4
#define SREG sw
#define LREG lw
#endif

.section .text.tinygo_startTask
.global  tinygo_startTask
.type    tinygo_startTask, %function
tinygo_startTask:
    // Small assembly stub for starting a goroutine. This is already run on the
    // new stack, with the callee-saved registers already loaded.
    // Most importantly, s0 contains the pc of the to-be-started function and s1
    // contains the only argument it is given. Multiple arguments are packed
    // into one by storing them in a new allocation.

    // Set the first argument of the goroutine start wrapper, which contains all
    // the arguments.
    mv    a0, s1

    // Branch to the "goroutine start" function. Use jalr to write the return
    // address to ra so we'll return here after the goroutine exits.
    jalr  s0

    // After return, exit this goroutine. This is a tail call.
    tail  tinygo_task_exit

.section .text.tinygo_swapTaskRISC
.global  tinygo_swapTaskRISC
.type    tinygo_swapTaskRISC, %function
tinygo_swapTaskRISC:
.global  tinygo_swapTask
.type    tinygo_swapTask, %function
.set     tinygo_swapTask, tinygo_swapTaskRISC

    // This function gets the following parameters:
    //   a0 = newStack uintptr
    //   a1 = oldStack *uintptr
    //   a2 = stack pointer to clear after switching, or nil

    // Keep the prior hart state in t0. It is not part of the task context.
    csrrci t0, mstatus, 8

    // Push all callee-saved registers.
    addi sp, sp, -(13*REGSIZE+FFRAME)
    SREG ra, (12*REGSIZE+FFRAME)(sp)
    SREG s11, (11*REGSIZE+FFRAME)(sp)
    SREG s10, (10*REGSIZE+FFRAME)(sp)
    SREG s9, (9*REGSIZE+FFRAME)(sp)
    SREG s8, (8*REGSIZE+FFRAME)(sp)
    SREG s7, (7*REGSIZE+FFRAME)(sp)
    SREG s6, (6*REGSIZE+FFRAME)(sp)
    SREG s5, (5*REGSIZE+FFRAME)(sp)
    SREG s4, (4*REGSIZE+FFRAME)(sp)
    SREG s3, (3*REGSIZE+FFRAME)(sp)
    SREG s2, (2*REGSIZE+FFRAME)(sp)
    SREG s1, (1*REGSIZE+FFRAME)(sp)
    SREG s0, (0*REGSIZE+FFRAME)(sp)

#ifdef __riscv_flen
    fsw fs0,   0(sp)
    fsw fs1,   4(sp)
    fsw fs2,   8(sp)
    fsw fs3,  12(sp)
    fsw fs4,  16(sp)
    fsw fs5,  20(sp)
    fsw fs6,  24(sp)
    fsw fs7,  28(sp)
    fsw fs8,  32(sp)
    fsw fs9,  36(sp)
    fsw fs10, 40(sp)
    fsw fs11, 44(sp)
#endif

    // Save the current stack pointer in oldStack.
    SREG sp,  0(a1)

    // Switch to the new stack pointer.
    mv sp,  a0

    // Clear the saved system stack only after switching back to it.
    beqz a2, 1f
    SREG zero, 0(a2)
1:

    // Pop all saved registers from this new stack.
    LREG ra, (12*REGSIZE+FFRAME)(sp)
    LREG s11, (11*REGSIZE+FFRAME)(sp)
    LREG s10, (10*REGSIZE+FFRAME)(sp)
    LREG s9, (9*REGSIZE+FFRAME)(sp)
    LREG s8, (8*REGSIZE+FFRAME)(sp)
    LREG s7, (7*REGSIZE+FFRAME)(sp)
    LREG s6, (6*REGSIZE+FFRAME)(sp)
    LREG s5, (5*REGSIZE+FFRAME)(sp)
    LREG s4, (4*REGSIZE+FFRAME)(sp)
    LREG s3, (3*REGSIZE+FFRAME)(sp)
    LREG s2, (2*REGSIZE+FFRAME)(sp)
    LREG s1, (1*REGSIZE+FFRAME)(sp)
    LREG s0, (0*REGSIZE+FFRAME)(sp)
#ifdef __riscv_flen
    flw fs0,   0(sp)
    flw fs1,   4(sp)
    flw fs2,   8(sp)
    flw fs3,  12(sp)
    flw fs4,  16(sp)
    flw fs5,  20(sp)
    flw fs6,  24(sp)
    flw fs7,  28(sp)
    flw fs8,  32(sp)
    flw fs9,  36(sp)
    flw fs10, 40(sp)
    flw fs11, 44(sp)
#endif
    addi sp, sp, 13*REGSIZE+FFRAME

    // Restore the interrupt-enable state.
    andi t0, t0, 8
    beqz t0, 2f
    csrsi mstatus, 8
2:

    // Return into the task.
    ret
