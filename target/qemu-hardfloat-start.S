// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Test-only (see qemu-hardfloat.ld): turn the FPU on (mstatus.FS =
// Initial) before anything else runs, then go on to TinyGo's _start.
.section .init.fpu, "ax"
.global qemu_fpu_on
qemu_fpu_on:
    li      t0, (1 << 13)
    csrs    mstatus, t0
    fscsr   zero
    j       _start
