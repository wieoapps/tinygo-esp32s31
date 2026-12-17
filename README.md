# tinygo-esp32s31

TinyGo support for the Espressif ESP32-S31: the chip (target, start-up,
runtime, GPIO, PSRAM, flash, both cores), Wi-Fi and the Bluetooth
controller, with Espressif's radio blobs running under a small
preemptive kernel on the second core.

It is all Go apart from Espressif's closed radio libraries: the blobs'
OS adapter, the Wi-Fi regulatory tables and the Bluetooth pairing crypto
are Go too, and no C is compiled.

TinyGo has no ESP32-S31 support upstream. This repository adds it from
outside, without patching TinyGo: `build.sh` assembles an overlay
TINYGOROOT (symlinks to an installed TinyGo 0.45 plus the files here)
and builds with it. The S31 support lives here, outside TinyGo, for now.
For Wi-Fi on the ESP32-C3 and ESP32-S3, see TinyGo's own
[espradio](https://github.com/tinygo-org/espradio).

## Status

Early, but it runs real programs. Tested on the Waveshare ESP32-S31-Zero,
N16R16 (16 MB flash, 16 MB PSRAM) and N32R32 (32 MB flash, 32 MB PSRAM).

What works on those boards:

- Boot straight from the mask ROM (the program takes the 2nd-stage
  bootloader's place at flash 0x2000), code in SRAM or run from flash
  through the cache.
- CPU at 300 MHz from the CPLL, SYSTIMER time, sleeping on a SYSTIMER
  alarm through the CLIC, output on the USB Serial/JTAG.
- GPIO, the onboard WS2812 (bit-banged), the TRNG (`machine.GetRNG`),
  the watchdog, `machine.DeviceID`.
- Goroutine switches that keep the float registers (the target is
  ilp32f, as the blobs are; TinyGo's own RISC-V task switch doesn't save
  them).
- The in-package PSRAM (octal, 80 MHz, size detected), with the Go heap
  in it (`import _ ".../psramheap"`).
- Flash read, erase and write with the caches off and core 1 parked
  (package `flash`), all 32 MB of an N32R32 module's flash; the chip's
  size is read from the chip (SFDP, else its JEDEC ID).
- Core 1 running a preemptive kernel (package `kernel`): threads with
  priorities, a 1 ms tick, semaphores, interrupt handlers.
- Wi-Fi: scan, promiscuous listening, joining a WPA2 network, an open
  access point; lneto on top for DHCP, ICMP and TCP (package `netif`).
- The Bluetooth controller in dual mode (Classic BR/EDR and LE) over an
  H4 HCI transport (`radio.HCI`), driven by the Go host stack
  [tinygo-bluetooth-classic](https://github.com/wieoapps/tinygo-bluetooth-classic):
  inquiry, Secure Simple Pairing, A2DP to a speaker.
- Wi-Fi and Bluetooth at the same time, sharing the radio through
  Espressif's coexistence library.

## How it fits together

Espressif's Wi-Fi and Bluetooth blobs expect a preemptive RTOS with
priorities; TinyGo's scheduler is cooperative. So the S31 is split the
way a Pico W is split between its RP2040 and its radio chip:

- **Core 1 is the "radio chip".** It runs the blobs under package
  `kernel`, written in Go but with no GC heap, no goroutines and no
  channels. The OS adapter the blobs call is Go, in package `radio`:
  its tables and structs are laid out as ESP-IDF's headers have them
  (offsets checked at compile time), with no C of its own. What the
  blobs need of ESP-IDF's open C is ported to Go too: the Wi-Fi
  regulatory tables (`radio/regulatory.go`) and the Bluetooth
  controller's pairing crypto (`radio/tinycrypt`).
- **Core 0 runs the TinyGo program** as usual, with the `tasks`
  scheduler.
- The cores share only rings of bytes (package `ring`) in static memory:
  Ethernet frames for lneto one way, H4 packets for the Bluetooth host
  the other, plus a command ring and a cross-core interrupt.

| Package / directory | What it is |
|---|---|
| `target/` | Target JSON, linker scripts (`esp32s31.ld`: SRAM only; `esp32s31-xip.ld`: code in flash; `esp32s31-radio.ld`: with the radio blobs), start-up assembly; `qemu-hardfloat` for testing the task switch on QEMU |
| `overlay/src/` | Files added to TinyGo's tree: `runtime` (clocks, PMU, PSRAM, core 1 start), `machine`, `internal/task` (float-aware RISC-V task switch), `runtime/interrupt`; `device/esp/esp32s31.go` is generated from the SVD |
| `kernel` | The preemptive kernel for core 1 |
| `ring` | Single-producer single-consumer packet rings between the cores |
| `radio` | Modem clocks, PHY, the blobs' OS adapter, Wi-Fi station and access point, coexistence, the Bluetooth controller and its HCI transport |
| `radio/tinycrypt` | The Bluetooth controllers' pairing crypto, ported from ESP-IDF's TinyCrypt: SHA-256, HMAC-SHA-256, AES-128, AES-CMAC, P-192/P-256 key pairs and ECDH; allocation-free, with NIST test vectors and an A/B test against the C |
| `btcoex` | Tells coexistence when a tinygo-bluetooth-classic host's A2DP streams start and stop |
| `netif` | The Wi-Fi station as a network device for lneto (the CYW43439 driver's method set) |
| `psramheap` | Import it to move the Go heap to PSRAM |
| `flash` | Flash read, erase, write, and installing an image staged in flash |
| `tools/` | `fetchblobs.sh`, `radiobuild.sh`, `gendevice.sh` (+ `svdfix`), `mkimage` (the ROM's image format), `checkiram` (the code that must run from SRAM doesn't reach into flash), `elfinfo` |
| `examples/` | `hello`, `psram`, `flashtest`, `wifiscan`, `wifijoin`, `btspeaker`, `cryptobench` |
| `tests/` | `fpuswitch.sh`: the float task switch on QEMU |
| `.github/workflows/` | CI: builds every example, runs the host tests and `fpuswitch` on QEMU |

## Building

You need TinyGo 0.45 (it uses TinyGo's LLVM and picolibc; `build.sh`
stops on 0.44 and older, whose target format differs, and newer
versions print a warning: check `overlay/` against them), Go 1.24 or later, git, and esptool 5.2 or later to flash (the first release that
knows the ESP32-S31).

Fetch the other projects' files first, once:

```sh
tools/fetchblobs.sh        # into ./ext
```

The same files are also attached to each release (for this one, the
[v0.1.0 release](https://github.com/wieoapps/tinygo-esp32s31/releases/tag/v0.1.0)
as `tinygo-esp32s31-ext-v0.1.0.tar.gz`), in case a pinned commit
disappears upstream: check it against the `.sha256` next to it and
unpack it in the repository's root (`tar -xzf tinygo-esp32s31-ext-v0.1.0.tar.gz`
gives `./ext`). `ext/MANIFEST.txt` lists each project's repository and
commit, and every file's SHA-256. Each project's licence and notices
are in its directory.

That fetches, at pinned commits: Espressif's ESP32-S31 Wi-Fi, PHY,
coexistence and Bluetooth controller blobs, ESP-IDF's WPA supplicant
library (as esp-wifi-sys builds it), the ROM's symbol scripts (esp-hal),
the S31's SVD (esp-pacs) and TinyGo's `gen-device-svd`, plus ESP-IDF's
Wi-Fi headers, regulatory tables and tinycrypt, which only the host tests
use (to compare the Go ports with the C). Nothing of it is committed
here (`.gitignore`), and nothing of it is run except `gen-device-svd`,
which generates `overlay/src/device/esp/esp32s31.go` on the first build.

A program without the radio:

```sh
./build.sh examples/hello out/hello            # out/hello.elf, out/hello.bin
TARGET=esp32s31-xip ./build.sh examples/hello out/hello-xip   # code in flash: also out/hello-xip.xip.bin
S31_FLASH_MB=32 ./build.sh examples/psram out/psram           # a 32 MB header (optional)
```

A program with Wi-Fi or Bluetooth:

```sh
tools/radiobuild.sh examples/wifiscan out/wifiscan
S31_LDFLAGS="-X 'main.ssid=MyWiFi' -X 'main.pass=secret'" \
  tools/radiobuild.sh examples/wifijoin out/wifijoin
S31_LDFLAGS="-X main.speaker=AA:BB:CC:DD:EE:FF" \
  tools/radiobuild.sh examples/btspeaker out/btspeaker
tools/radiobuild.sh examples/cryptobench out/cryptobench
```

Each gives `out/NAME.elf`, `out/NAME.bin` and `out/NAME.xip.bin` (the
code in flash). Programs that use package `flash` are built with
`tools/radiobuild.sh` too, radio or not: it links the ROM's flash
functions.

```sh
tools/radiobuild.sh examples/flashtest out/flashtest
```

Settings go in with `-X` (`S31_LDFLAGS`), so a Wi-Fi password ends up in
the image: keep `out/` to yourself.

Useful environment variables (see the scripts' headers for all):
`S31_OUT` (output and overlay root), `S31_BLOBS` (where the fetched
files are), `S31_FLASH_MB` (the flash size in MB the image header gives,
16 by default; set, it also overrides the size package `flash` reads
from the chip), `S31_STACK` (goroutine stack size, e.g. `16KB`),
`S31_CFLAGS` (overrides, e.g. `-DS31_NEW_CFG`; no C is compiled), `S31_BT=0` (no
Bluetooth), `BUILD_LOCK` (a lock directory for shared machines).

## Flashing

The image goes at 0x2000, where the ROM looks for the 2nd-stage
bootloader; code linked for flash goes in a second file at 0x10000
(`esp32s31-xip`) or 0x20000 (radio programs):

```sh
esptool --chip esp32s31 --port PORT write-flash 0x2000 out/hello.bin
esptool --chip esp32s31 --port PORT write-flash 0x2000 out/hello-xip.bin 0x10000 out/hello-xip.xip.bin
esptool --chip esp32s31 --port PORT write-flash 0x2000 out/wifijoin.bin 0x20000 out/wifijoin.xip.bin
```

(PORT is the board's USB serial port: `/dev/ttyACM0` on Linux,
`/dev/cu.usbmodem...` on a Mac, `COMn` on Windows.) Every radio program,
and `flashtest`, is flashed as `wifijoin` is.

Always pass `--port`: without it esptool probes every serial port. The
programs here keep the USB Serial/JTAG alive, so esptool can reset the
chip into download mode by itself. The board's factory firmware turns
USB off about a second after it starts: run esptool right as the port
appears, and its reset sequence leaves the chip in download mode.

Then open the USB serial port (any terminal; keep DTR and RTS low, or the
chip resets into download mode).

## Examples

- **hello**: says hello once a second, steps the WS2812 through red,
  green, blue, off, toggles GPIO54, reports the CPU clock and a float
  check.
- **psram**: the PSRAM's bring-up report, a pattern test over it with
  throughput, and allocations on the heap in it, every 10 s.
- **flashtest**: package `flash` on the board: prints the size it read
  from the chip and the JEDEC ID, erases, writes and reads back the last
  sector and, on a 32 MB chip, sectors above 16 MB, and checks the
  sectors 16 MB below them are untouched. It overwrites those sectors.
- **wifiscan**: Wi-Fi up on core 1, a scan, then a second of promiscuous
  listening on each channel.
- **wifijoin**: joins a WPA2 network, DHCP through lneto, then answers
  ping; with `-X main.dial=host:port` it also opens a TCP connection,
  with `-X main.tput=host:port` it measures TCP throughput. With
  `-X main.speaker=ADDR` it also plays a tone to that Bluetooth speaker
  while Wi-Fi works and reports how long the A2DP sends take
  (Wi-Fi and Bluetooth coexistence; `-X main.nohook=1` leaves
  `btcoex` out, for comparing).
- **btspeaker**: the Go Bluetooth host on the S31's controller: an
  inquiry, then with `-X main.speaker=ADDR` it pairs with a speaker and
  plays a tone over A2DP.
- **cryptobench**: times the pairing crypto (`radio/tinycrypt`) on core
  1 under the kernel, where the controller calls it.

## Tests

Host tests (`go test ./ring ./flash ./radio/...`) need no board:

- `radio/tinycrypt`: NIST CAVP vectors (SHA-256 short, long and Monte
  Carlo, HMAC-SHA-256, AES-128 known answers, AES-CMAC, ECC CDH on P-192
  and P-256, public key validation), FIPS-197, RFC 4231 and RFC 4493;
  with clang and the fetched ESP-IDF, an A/B test against ESP-IDF's C
  tinycrypt on the same random stream (same keys, shared secrets,
  validation results, digests and MACs; `AB_N` iterations).
- `flash`: the flash size from SFDP density words and JEDEC IDs.
- `radio`: the regulatory tables against ESP-IDF's C byte for byte
  (with clang and the fetched ESP-IDF), and that every random-number
  hook draws from the TRNG.

`go test -bench . ./radio/tinycrypt` times the crypto on the host, and
`CBENCH=1 go test -run CBench ./radio/tinycrypt` times ESP-IDF's C built
with clang -O2 (a host comparison only: not TinyGo on the S31).

## Random numbers

Every random number the blobs ask for (Wi-Fi's, the WPA supplicant's
nonces and keys, the Bluetooth controller's) and the pairing keys mix a
word from the TRNG (`TRNG_CRC_SYNC_DATA`, set up as ESP-IDF's
`rng_ll_enable`) into a xorshift state; Wi-Fi and Bluetooth start the
TRNG before the blobs do. `machine.GetRNG` gives programs the same
TRNG, with several samples mixed per word.

## Performance of the Go crypto

On an ESP32-S31 at 300 MHz, core 1 under the kernel, median of 100 runs
(`examples/cryptobench`), against ESP-IDF's C tinycrypt built the same
way (TinyGo's clang, code in flash):

| Operation | C (µs) | Go (µs) | Go / C |
|---|---|---|---|
| P-192 key pair | 24,950 | 23,960 | 0.96 |
| P-192 ECDH | 24,681 | 23,615 | 0.96 |
| P-256 key pair | 62,809 | 60,552 | 0.96 |
| P-256 ECDH | 62,372 | 59,981 | 0.96 |
| P-256 public key check | 55.0 | 54.1 | 0.98 |
| SHA-256, 1 KB | 346.7 | 326.6 | 0.94 |
| HMAC-SHA-256, 1 KB | 445.3 | 412.8 | 0.93 |
| AES-128, one block | 20.2 | 16.8 | 0.83 |
| AES-CMAC, 64 B | 107.8 | 91.1 | 0.85 |

Secure Simple Pairing with a speaker (connection to encryption on, which
includes the controller's ECDH) took the same with both: 440-510 ms.

## Known limits

- **Not upstream.** The overlay is made for TinyGo 0.45's file names
  (it replaces four of TinyGo's files; NOTICE lists them).
  TinyGo's library cache key doesn't include `-march`: after changing the
  target's features, delete TinyGo's cached `*-ilp32f-*` libraries.
- **Code on core 1 must never allocate**, start goroutines, use channels,
  `defer`, maps, `time` or `println`, and must hold no pointers into the
  GC heap: TinyGo's collector doesn't know about core 1.
- **Pinned blobs.** The OS adapter matches the blob generation of ESP-IDF
  v6.1-255-g4dbfecac7e3 (struct versions and magics are checked by the
  blobs); `tools/fetchblobs.sh` fetches that generation. Newer
  `esp32s31-bt-lib` releases have a different ABI. Newer Wi-Fi blobs
  (those of ESP-IDF master from November 2026 on) added
  `wifi_task_stack_size` to the init config, which moves its magic:
  `radio.Start` finds the layout in the blob's own code (the offset
  `wifi_menuconfig_init` loads the magic from; `radio.WiFiConfigLayout`
  says which), so the same program works with both.
  `S31_CFLAGS=-DS31_NEW_CFG` or `-DS31_OLD_CFG` force one layout. Those
  newer Wi-Fi blobs also need the PHY and coexistence blobs and the
  ROM's linker scripts of the same ESP-IDF (`S31_BLOBS`, `S31_ROM`), and
  build without Bluetooth (`S31_BT=0`): with the pinned Bluetooth
  controller linked next to the newer coexistence blob, Wi-Fi hangs at
  start. Tested: `wifiscan` and `wifijoin` (`S31_BT=0`) with the blobs of
  ESP-IDF master bb130c2 (December 2026) join and scan.
- **Bluetooth Classic links:** the controller is configured for 2 BR/EDR
  links and 4 send buffers by default (ESP-IDF's); a program asks for
  more with `radio.StartBTConfig(radio.BTConfig{Mode: radio.BTModeDual,
  ClassicLinks: 4, ClassicTxBuffers: 8})` (up to 7 links and 32
  buffers). The old `S31_CFLAGS="-DS31_BR_ACL=4 -DS31_BR_TXBUF=8"` still
  sets the defaults, but is deprecated.
  One speaker per S31: two at once from one S31 was tested and stutters.
- **Bluetooth LE:** the controller runs in dual mode, but there is no Go
  LE host here; tinygo-bluetooth-classic is Classic only.
- **Coexistence:** Espressif's scheme only knows A2DP is streaming if
  the Bluetooth host says so; without it Bluetooth sends can stall for
  100-180 ms while Wi-Fi has the radio. The host calls
  `radio.A2DPStream` when a stream starts, is suspended or closes;
  package `btcoex` does that for tinygo-bluetooth-classic
  (`btcoex.WatchSource(src)`, as the examples do). Measured with
  `wifijoin` playing to a speaker while the S31 answered 50 pings a
  second of 1400 bytes, 5 minutes each: with the hook, 1 send in 16,343
  took over 50 ms (the longest 53 ms); without it, 2,520 in 10,075 did
  (37 over 100 ms, the longest 191 ms), and the stream fell behind real
  time. Modem sleep is off on both radios. The kernel's timers tick in
  milliseconds: the blobs never asked for a timer under 1 ms in those
  runs (about 39,000 arms), so a finer tick wouldn't help them.
- **Wi-Fi:** tested with WPA2-PSK networks; the access point is open
  only.
- **Power:** core 1's idle loop spins instead of waiting with `wfi`
  (`kernel.IdleWFI`): with the PMU set up as the PHY calibration needs,
  both cores in `wfi` at once left core 0's timer unable to wake it.
- **Peripherals:** `machine` has GPIO, the TRNG and the watchdog; no
  UART, SPI, I2C, I2S or RMT drivers yet. The CPU clock is fixed at
  300 MHz (`runtime.CPUMHz`, which `machine.CPUFrequency` returns).
- **Flash size:** package `flash` reads the chip's size at its first
  call: the density in the chip's SFDP tables (JESD216), else the
  capacity byte of its JEDEC ID, else 16 MB (`flash.SizeSource` says
  which). `S31_FLASH_MB` overrides it. The size in the image header
  stays a build setting (`S31_FLASH_MB`, default 16): the ROM reads the
  image with 3-byte addresses whatever the header says, so 16 MB boots
  on bigger chips too, and the header is written before the program
  runs. Above 16 MB package `flash` sets the chip's Extended Address
  Register around each operation (the ROM's functions send 3-byte
  addresses), tested on the GigaDevice GD25Q256 of the N32R32 module.
  Programs linked for flash use at most 15 MB of it (14 MB for radio
  programs).

## Changes

**v0.1.0**: the first release.

## Contributing and reporting issues

Issues and pull requests are welcome on GitHub. For a bug, say which
board and module (flash and PSRAM size), the TinyGo and esptool
versions, and include the serial output.

## Licence

Copyright (c) 2026, Wieo AB. BSD 3-Clause, see [LICENSE](LICENSE), except
the parts copied from or based on other projects (TinyGo, esp-hal,
ESP-IDF), which keep their own terms: each file's header says which,
and [NOTICE](NOTICE) lists them.

Espressif's blobs are not part of this repository's source
(`tools/fetchblobs.sh` fetches them; a copy is attached to each
release with their licences). Firmware built with them must ship their licence (Apache
License 2.0) and notices: in particular, firmware with the Bluetooth
controller must ship Espressif's NOTICE from esp32s31-bt-lib
(`ext/esp32s31-bt-lib/NOTICE`, naming Apache Mynewt NimBLE and the Zephyr
Project), and firmware with the radio the licences of the WPA supplicant (Wi-Fi),
TinyCrypt and micro-ecc (Bluetooth) listed in NOTICE.
