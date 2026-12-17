#!/bin/sh
# Copyright (c) 2026, Wieo AB
# SPDX-License-Identifier: BSD-3-Clause
#
# Runs tests/fpuswitch on QEMU (qemu-system-riscv32, virt) with the
# qemu-hardfloat test target: the float-aware task switch must PASS;
# UNPATCHED_TASK=1 (TinyGo's own switch) is expected to FAIL.
set -e
here=$(cd "$(dirname "$0")/.." && pwd)
out=${S31_OUT:-$here/out}/fpuswitch${UNPATCHED_TASK:+-unpatched}
TARGET=qemu-hardfloat "$here/build.sh" tests/fpuswitch "$out" >/dev/null
# QEMU doesn't exit by itself here (and ignores SIGALRM): stop it after 15 s.
qemu-system-riscv32 -machine virt,aclint=on -smp 1 -nographic -bios none \
	-device virtio-rng-device -kernel "$out.elf" >"$out.log" 2>&1 &
pid=$!
(sleep 15; kill "$pid" 2>/dev/null) &
wait "$pid" || true
tr -d '\r' <"$out.log" | grep -E 'fpuswitch|worker|panic|trap|mcause' | head -20
