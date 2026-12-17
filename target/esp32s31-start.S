// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

// Entry point for the ESP32-S31 (all three linker scripts).
//
// The mask ROM has copied our RAM segments into HP SRAM and jumps here on
// core 0, on its own stack (just below 0x2F07CFB0), with interrupts off.
// Core 1 stays stalled until something releases it. Flash isn't mapped
// (stage 1 runs entirely from SRAM, see esp32s31.ld).
//
// What has to happen before Go code runs:
//   - mstatus.FS: the target is ilp32f (the Wi-Fi/Bluetooth blobs are), so
//     the compiler uses the FPU anywhere; with FS = Off (0) the first float
//     instruction traps. Set it to Initial (1) and clear fcsr.
//   - mtvec: point traps at TinyGo's handleInterruptASM (direct mode), so a
//     fault prints mcause/mepc (runtime handleInterrupt) instead of jumping
//     into whatever vector the ROM left.
// Then TinyGo's generic _start (src/device/riscv/start.S) sets sp and gp
// and calls runtime main.

.section .init
.global call_start_cpu0
.type call_start_cpu0,@function
call_start_cpu0:
    // No interrupts until the runtime wants them.
    csrci   mstatus, 8

    // FPU on: mstatus.FS (bits 14:13) = 01 (Initial).
    li      t0, (3 << 13)
    csrc    mstatus, t0
    li      t0, (1 << 13)
    csrs    mstatus, t0
    fscsr   zero

    // Trap entry, direct mode (low two bits 0). On this core's CLIC,
    // mtvec mode 0 is the CLINT-compatible mode: every trap goes to the
    // base address.
    la      t0, handleInterruptASM
    csrw    mtvec, t0

    // First sign of life, on the ROM's own console, still on the ROM's
    // stack: before our runtime, clocks or USB code can get it wrong.
    la      a0, s31_hello_msg
    call    ets_printf

    // Code in flash (esp32s31-xip.ld): map it through the cache first, as
    // ESP-IDF's bootloader does with the ROM's functions. _xip_pages is 0
    // when everything is in SRAM (esp32s31.ld).
    //   Cache_FLASH_MMU_Init(); Cache_FLASH_MMU_Set(0, _xip_vaddr, _xip_flash,
    //   64, _xip_pages, 0); Cache_Invalidate_All(CACHE_MAP_MASK)
    la      t0, _xip_pages
    beqz    t0, 1f
    call    Cache_FLASH_MMU_Init
    li      a0, 0
    la      a1, _xip_vaddr
    la      a2, _xip_flash
    li      a3, 64
    la      a4, _xip_pages
    li      a5, 0
    call    Cache_FLASH_MMU_Set
    li      a0, 0x13
    call    Cache_Invalidate_All
1:
    j       _start

.section .rodata.s31_hello_msg
s31_hello_msg:
    .asciz "esp32s31: call_start_cpu0\r\n"

// Core 1's entry (runtime.StartCore1 hands this address to the ROM, which
// jumps here on core 1). Same CPU set-up as core 0, its own stack, the
// same gp; then the Go function the runtime was given. Core 1 must not
// use the scheduler or the heap: those belong to core 0.
.section .text.call_start_cpu1
.global call_start_cpu1
.type call_start_cpu1,@function
.align 2
call_start_cpu1:
    csrci   mstatus, 8
    li      t0, (3 << 13)
    csrc    mstatus, t0
    li      t0, (1 << 13)
    csrs    mstatus, t0
    fscsr   zero
.option push
.option norelax
    la      gp, __global_pointer$
.option pop
    la      sp, s31_core1_stack_top
    la      t0, handleInterruptASM
    csrw    mtvec, t0
    call    s31_core1_main
2:
    wfi
    j       2b

.section .bss.s31_core1_stack
.align 4
.space 16384
.global s31_core1_stack_top
s31_core1_stack_top:

// The radio kernel's trap entry on core 1 (the kernel
// package). Every trap there (the tick, an interrupt, a thread's
// ecall to yield or block) saves the whole thread on its stack, asks the
// Go scheduler (s31_k_switch) for the stack of the thread to run next and
// returns into that one. Frame, 272 bytes (words): x1, x5-x31 at their
// register number (sp is the frame, gp/tp never change), f0-f31 at 32,
// fcsr 64, mepc 65, mstatus 66, mcause 67 (CLIC mode keeps the previous
// level and mode bits in mcause for mret). 64-byte aligned: CLIC mode.
.section .text.s31_k_trap
.global s31_k_trap
.type s31_k_trap,@function
.balign 64
s31_k_trap:
    addi    sp, sp, -272
    sw      x1, 4(sp)
    sw      x5, 20(sp)
    sw      x6, 24(sp)
    sw      x7, 28(sp)
    sw      x8, 32(sp)
    sw      x9, 36(sp)
    sw      x10, 40(sp)
    sw      x11, 44(sp)
    sw      x12, 48(sp)
    sw      x13, 52(sp)
    sw      x14, 56(sp)
    sw      x15, 60(sp)
    sw      x16, 64(sp)
    sw      x17, 68(sp)
    sw      x18, 72(sp)
    sw      x19, 76(sp)
    sw      x20, 80(sp)
    sw      x21, 84(sp)
    sw      x22, 88(sp)
    sw      x23, 92(sp)
    sw      x24, 96(sp)
    sw      x25, 100(sp)
    sw      x26, 104(sp)
    sw      x27, 108(sp)
    sw      x28, 112(sp)
    sw      x29, 116(sp)
    sw      x30, 120(sp)
    sw      x31, 124(sp)
    fsw     f0, 128(sp)
    fsw     f1, 132(sp)
    fsw     f2, 136(sp)
    fsw     f3, 140(sp)
    fsw     f4, 144(sp)
    fsw     f5, 148(sp)
    fsw     f6, 152(sp)
    fsw     f7, 156(sp)
    fsw     f8, 160(sp)
    fsw     f9, 164(sp)
    fsw     f10, 168(sp)
    fsw     f11, 172(sp)
    fsw     f12, 176(sp)
    fsw     f13, 180(sp)
    fsw     f14, 184(sp)
    fsw     f15, 188(sp)
    fsw     f16, 192(sp)
    fsw     f17, 196(sp)
    fsw     f18, 200(sp)
    fsw     f19, 204(sp)
    fsw     f20, 208(sp)
    fsw     f21, 212(sp)
    fsw     f22, 216(sp)
    fsw     f23, 220(sp)
    fsw     f24, 224(sp)
    fsw     f25, 228(sp)
    fsw     f26, 232(sp)
    fsw     f27, 236(sp)
    fsw     f28, 240(sp)
    fsw     f29, 244(sp)
    fsw     f30, 248(sp)
    fsw     f31, 252(sp)
    frcsr   t0
    sw      t0, 256(sp)
    csrr    t0, mepc
    sw      t0, 260(sp)
    csrr    t0, mstatus
    sw      t0, 264(sp)
    csrr    a1, mcause
    sw      a1, 268(sp)
    mv      a0, sp
    call    s31_k_switch
    mv      sp, a0
    lw      t0, 268(sp)
    csrw    mcause, t0
    lw      t0, 264(sp)
    csrw    mstatus, t0
    lw      t0, 260(sp)
    csrw    mepc, t0
    lw      t0, 256(sp)
    fscsr   t0
    flw     f0, 128(sp)
    flw     f1, 132(sp)
    flw     f2, 136(sp)
    flw     f3, 140(sp)
    flw     f4, 144(sp)
    flw     f5, 148(sp)
    flw     f6, 152(sp)
    flw     f7, 156(sp)
    flw     f8, 160(sp)
    flw     f9, 164(sp)
    flw     f10, 168(sp)
    flw     f11, 172(sp)
    flw     f12, 176(sp)
    flw     f13, 180(sp)
    flw     f14, 184(sp)
    flw     f15, 188(sp)
    flw     f16, 192(sp)
    flw     f17, 196(sp)
    flw     f18, 200(sp)
    flw     f19, 204(sp)
    flw     f20, 208(sp)
    flw     f21, 212(sp)
    flw     f22, 216(sp)
    flw     f23, 220(sp)
    flw     f24, 224(sp)
    flw     f25, 228(sp)
    flw     f26, 232(sp)
    flw     f27, 236(sp)
    flw     f28, 240(sp)
    flw     f29, 244(sp)
    flw     f30, 248(sp)
    flw     f31, 252(sp)
    lw      x1, 4(sp)
    lw      x5, 20(sp)
    lw      x6, 24(sp)
    lw      x7, 28(sp)
    lw      x8, 32(sp)
    lw      x9, 36(sp)
    lw      x10, 40(sp)
    lw      x11, 44(sp)
    lw      x12, 48(sp)
    lw      x13, 52(sp)
    lw      x14, 56(sp)
    lw      x15, 60(sp)
    lw      x16, 64(sp)
    lw      x17, 68(sp)
    lw      x18, 72(sp)
    lw      x19, 76(sp)
    lw      x20, 80(sp)
    lw      x21, 84(sp)
    lw      x22, 88(sp)
    lw      x23, 92(sp)
    lw      x24, 96(sp)
    lw      x25, 100(sp)
    lw      x26, 104(sp)
    lw      x27, 108(sp)
    lw      x28, 112(sp)
    lw      x29, 116(sp)
    lw      x30, 120(sp)
    lw      x31, 124(sp)
    addi    sp, sp, 272
    mret

// A new kernel thread starts here (its first frame's mepc).
.section .text.s31_k_entry
.global s31_k_entry
.type s31_k_entry,@function
.align 2
s31_k_entry:
    call    s31_k_thread_main
3:
    j       3b

// Only programs with the kernel package define these.
.weak s31_k_switch
.weak s31_k_thread_main

// The PSRAM request (runtime psram_esp32s31.go): 0, PSRAM off, unless the
// program defines its own s31_psram_config (package psramheap does).
.section .text.s31_psram_config_default
.weak s31_psram_config
.type s31_psram_config,@function
.align 2
s31_psram_config:
    li      a0, 0
    ret
