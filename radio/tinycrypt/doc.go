// Copyright (c) 2026, Wieo AB (the Go port)
// SPDX-License-Identifier: BSD-3-Clause
// Ported from TinyCrypt's micro-ecc as ESP-IDF has it
// (https://github.com/espressif/esp-idf, components/bt/common/tinycrypt):
// Copyright (c) 2014 Kenneth MacKay: SPDX-License-Identifier: BSD-2-Clause;
// Copyright (c) 2017 Intel Corporation: SPDX-License-Identifier: BSD-3-Clause;
// Espressif's changes Copyright 2025-2026 Espressif Systems (Shanghai) CO LTD:
// SPDX-License-Identifier: Apache-2.0

// Package tinycrypt is the Bluetooth controllers' pairing crypto for the
// ESP32-S31: SHA-256, HMAC-SHA-256, AES-128 (encryption),
// AES-CMAC, and P-192/P-256 key pairs and ECDH. It is a Go port of the
// parts of ESP-IDF's copy of TinyCrypt (components/bt/common/tinycrypt,
// ESP-IDF v6.1-255-g4dbfecac7e3, TinyCrypt 0.2.8 with micro-ecc's P-192
// added by Espressif) that radio/btosi.go uses, which earlier versions
// linked as C. Same algorithms, same results, same
// side-channel behaviour as the C (the scalar multiplication's
// regularised Montgomery ladder with a random initial Z, the
// branch-free modular add/sub), and the same software paths ESP-IDF
// takes without an ECC accelerator.
//
// It runs on core 1 under the kernel, so nothing here allocates, starts
// goroutines or uses maps, defer, time or fmt: fixed-size state structs
// and arrays only (Go's crypto/* allocate). The random source is a type
// parameter, so the hardware RNG's Fill is a direct call.
//
// Licences: TinyCrypt is BSD-3-Clause (Intel), micro-ecc BSD-2-Clause
// (Kenneth MacKay); their texts are in LICENSE.tinycrypt. Espressif's
// changes are Apache-2.0 (ESP-IDF's LICENSE). Changes in this port: Go
// instead of C, Go types and errors instead of the C API's state pointers
// and TC_CRYPTO_* codes, carries via math/bits.
package tinycrypt
