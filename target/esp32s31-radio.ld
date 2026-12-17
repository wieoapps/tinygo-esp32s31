/*
 * Copyright (c) 2026, Wieo AB
 * SPDX-License-Identifier: BSD-3-Clause
 */

/* esp32s31-radio.ld: esp32s31-xip.ld plus the radio blobs' sections
 * (tools/radiobuild.sh includes it with the ROM's symbol scripts).
 *
 * Linker script for the ESP32-S31, stage 2:
 * code and constant data in flash, run through the cache at 0x40020000
 * (flash offset 0x20000, flashed from out/<prog>.xip.bin); the startup,
 * the trap entry, data and bss in HP SRAM, loaded by the mask ROM. The
 * startup code (esp32s31-start.S) maps the flash before it jumps into the
 * runtime. Otherwise as esp32s31.ld, whose notes follow.
 *
 * Memory (ESP-IDF components/soc/esp32s31/include/soc/soc.h and
 * esptool targets/esp32s31.py):
 *   - HP SRAM 0x2F000000-0x2F080000 (512 KB), one address space for code
 *     and data (no separate IRAM/DRAM aliases as on the ESP32-C3).
 *   - The ROM's own stack is 0x2F07AFB0-0x2F07CFB0 (SOC_ROM_STACK_START,
 *     SOC_ROM_STACK_SIZE) and the ROM's data/bss is above it, up to
 *     0x2F080000. The ROM loader runs on that stack while it copies our
 *     segments in, so nothing loadable may go above 0x2F07AFB0; ROM
 *     functions we call later still use their data above 0x2F07CFB0.
 *     ESP-IDF's app uses SRAM up to 0x2F07AFC0 (ld.hp_mem_defs) for the
 *     same reason.
 *   - LP SRAM 0x2E000000-0x2E008000 (32 KB): unused for now.
 *   - Flash (and the in-package PSRAM at 0x50000000) are reached through
 *     the cache/MMU at 0x40000000 (64 KB pages). Not used in stage 1: the
 *     ROM loader only copies segments with RAM addresses, and there is no
 *     2nd-stage bootloader to map flash for us. Stage 2 (when the radio
 *     blobs make the program bigger than SRAM) maps flash itself, as
 *     TinyGo's esp32c6 startup does (Cache_MSPI_MMU_Set): esp32s31-xip.ld and
 *     esp32s31-radio.ld.
 *
 * The image is flashed at 0x2000, where the ROM looks for the 2nd-stage
 * bootloader (esptool BOOTLOADER_FLASH_OFFSET for the S31): like TinyGo's
 * own ESP32 targets, the program *is* the bootloader.
 */

MEMORY
{
    SRAM (rwx) : ORIGIN = 0x2F000000, LENGTH = 0x2F07AFB0 - 0x2F000000
    /* 14 MB of the 16 MB flash, from offset 0x20000. */
    FLASH (rx) : ORIGIN = 0x40020000, LENGTH = 14M
}

ENTRY(call_start_cpu0)

SECTIONS
{
    /* The stack at the bottom of SRAM: an overflow runs off the start of
     * SRAM (a bus error) instead of silently into the globals. NOLOAD: the
     * ROM loader doesn't touch it, so the ROM's earlier use of this RAM
     * doesn't matter. */
    .stack (NOLOAD) :
    {
        . = ALIGN(16);
        . += _stack_size;
        _stack_top = .;
    } >SRAM

    /* Code. .init (call_start_cpu0) first, so it is easy to find in a dump;
     * the trap entry must be 4-byte aligned for mtvec (direct mode). */
    /* What runs before flash is mapped, or must not wait on it: the
     * startup, its message, the trap entry. */
    .iram : ALIGN(4)
    {
        KEEP(*(.init))
        /* 64-byte aligned: the core runs its CLIC in CLIC mode (mtvec
         * reads back mode 3), where the trap base drops the low 6 bits. */
        . = ALIGN(64);
        *(.text.handleInterruptASM)
        *(.rodata.s31_hello_msg)
        . = ALIGN(4);
        /* Our code that must not run from flash (runtime: the PSRAM
         * bring-up, the analog I2C). */
        *(.iram.s31 .iram.s31.*)
        . = ALIGN(4);
        /* The blobs' code that ESP-IDF keeps in RAM (interrupt paths,
         * code that runs while flash is busy). */
        *(.iram1 .iram1.* .iram0.* .iram.*)
        *(.wifi0iram .wifi0iram.* .wifirxiram .wifirxiram.* .wifislprxiram .wifislprxiram.*)
        *(.wifislpiram .wifislpiram.* .wifiextrairam .wifiextrairam.* .wifiorslpiram .wifiorslpiram.*)
        *(.phyiram .phyiram.* .coexiram .coexiram.* .btiram .btiram.* .bt_iram .bt_iram.*)
        *(.iram_btslp .iram_btslp.* .critical_iram .critical_iram.*)
        /* The BT controller's sleep paths (libble_app). */
        *(.iram_sleep .iram_sleep.* .iram_sleep_adv .iram_sleep_adv.* .iram_sleep_conn .iram_sleep_conn.*)
        *(.iram_single_sleep .iram_single_sleep.*)
        . = ALIGN(4);
    } >SRAM

    .text : ALIGN(4)
    {
        *(.text .text.*)
        . = ALIGN(4);
    } >FLASH

    .rodata : ALIGN(4)
    {
        /* The Wi-Fi regulatory tables the blob imports by name, Go globals
         * in sections of their own (radio/regulatory.go): their C names
         * here. */
        . = ALIGN(4);
        regdomain_table = .;
        KEEP(*(.rodata.regdomain_table))
        _regdomain_table_end = .;
        . = ALIGN(4);
        regulatory_data = .;
        KEEP(*(.rodata.regulatory_data))
        _regulatory_data_end = .;
        . = ALIGN(4);
        *(.rodata .rodata.* .srodata .srodata.*)
        /* The Wi-Fi blob's log format strings (ESP-IDF keeps them too). */
        *(.rodata_wlog_*)
        . = ALIGN(4);
        _xip_end = ABSOLUTE(.);
    } >FLASH

    /* Initialised globals: loaded by the ROM loader directly at their
     * address, so there is nothing to copy (_sidata == _sdata). */
    .data : ALIGN(4)
    {
        PROVIDE( __global_pointer$ = . + (4K / 2) );
        _sdata = ABSOLUTE(.);
        *(.sdata .sdata.*)
        *(.data .data.* .dram0.* .dram1 .dram1.* .dram.*)
        . = ALIGN(4);
        _edata = ABSOLUTE(.);
    } >SRAM
    _sidata = _sdata;

    /* Zero-initialised globals: cleared by the runtime (clearbss). */
    .bss (NOLOAD) : ALIGN(4)
    {
        _sbss = ABSOLUTE(.);
        *(.sbss .sbss.*)
        *(.bss .bss.*)
        *(COMMON)
        . = ALIGN(4);
        /* Data the Wi-Fi blob imports by name, filled in by package radio
         * (wifitab.go) before the blob starts: Go can't give a global a C
         * name. wifi_osi_funcs_t (version 9: 128 words), then the Wi-Fi
         * event base (a pointer to its name). */
        . = ALIGN(8);
        g_wifi_osi_funcs = .;
        . += 512;
        WIFI_EVENT = .;
        . += 4;
        /* Data the blobs import from ESP-IDF's C that only matters for
         * features we don't use (FTM tables, ...): zeros. */
        radio_zero_data = .;
        . += 1024;
        _ebss = ABSOLUTE(.);
    } >SRAM

    /DISCARD/ :
    {
        *(.eh_frame)
    }

    .tinygo_stacksizes (INFO) :
    {
        *(.tinygo_stacksizes)
    }
}

/* The blob's regdomain code linked without the Go tables would read
 * whatever follows the names. */
ASSERT(!DEFINED(ieee80211_get_regdomain) ||
       (_regdomain_table_end > regdomain_table && _regulatory_data_end > regulatory_data),
       "esp32s31-radio: the Wi-Fi blob needs radio/regulatory.go's tables (radio.keepRegulatory)")

/* The heap: the rest of SRAM, up to where the ROM's stack was (free once
 * our startup switched to _stack_top). Goroutine stacks come from the heap
 * and need 16 byte alignment. */
_heap_start = ALIGN(_ebss, 16);
_heap_end = ORIGIN(SRAM) + LENGTH(SRAM);

_globals_start = _sdata;
_globals_end = _ebss;

_stack_size = 8K;

/* 32 KB: radio programs keep their heap in PSRAM (psramheap); what is
 * left in SRAM is only the fallback should the PSRAM fail. */
ASSERT(_heap_end - _heap_start >= 32K, "esp32s31: less than 32 KB left for the heap")

/* ROM functions (ESP-IDF components/esp_rom/esp32s31/ld/esp32s31.rom.ld,
 * master ad20ded). ets_printf prints on the ROM's console (the
 * USB Serial/JTAG when the board is on USB): the startup code uses it to
 * say it got control, before any of our own drivers run. */
/* 64 KB pages to map from 0x40020000 (esp32s31-start.S). */
_xip_pages = (_xip_end - 0x40020000 + 0xFFFF) / 0x10000;

ets_printf = 0x2f800024;
ets_set_appcpu_boot_addr = 0x2f8000a8; /* core 1's entry (esp-rom-sys esp32s31.rom.ld) */
ets_delay_us = 0x2f80003c;
ets_get_cpu_frequency = 0x2f800040;
ets_update_cpu_frequency = 0x2f800044;
software_reset = 0x2f800094;
/* Cache (esp32s31.rom.ld): flash mapping (stage 2). */
Cache_Invalidate_All = 0x2f8005f8;
Cache_FLASH_MMU_Init = 0x2f8006bc;
Cache_FLASH_MMU_Set = 0x2f8006c4;

/* ROM functions of the PSRAM bring-up (runtime psram_esp32s31.go;
 * esp32s31.rom.ld). PROVIDE: radio builds also include the ROM's own
 * scripts. */
PROVIDE( esp_rom_spi_cmd_config = 0x2f80011c );
PROVIDE( esp_rom_spi_set_op_mode = 0x2f800124 );
PROVIDE( Cache_Invalidate_Addr = 0x2f8005e8 );
PROVIDE( Cache_WriteBack_Addr = 0x2f8005f0 );

/* Where the startup maps code in flash (esp32s31-start.S). */
_xip_vaddr = 0x40020000;
_xip_flash = 0x20000;
