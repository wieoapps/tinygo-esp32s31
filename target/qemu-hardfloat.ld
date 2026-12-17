/*
 * Copyright (c) 2026, Wieo AB
 * SPDX-License-Identifier: BSD-3-Clause
 */

/* Test-only target: TinyGo's riscv-qemu (QEMU virt), but ilp32f like the
 * ESP32-S31, to run the float-aware task switch somewhere before the board
 * exists. .init.fpu (qemu-hardfloat-start.S) comes first and jumps on
 * into TinyGo's _start (.init). */
MEMORY
{
    RAM (rwx) : ORIGIN = 0x80000000, LENGTH = 100M
}

REGION_ALIAS("FLASH_TEXT", RAM)

/* QEMU's -kernel jumps to the ELF entry: ours, not _start. */
ENTRY(qemu_fpu_on)

_stack_size = 2K;

SECTIONS
{
    .text.fpu :
    {
        KEEP(*(.init.fpu))
    } >FLASH_TEXT
}

INCLUDE "targets/riscv.ld"
