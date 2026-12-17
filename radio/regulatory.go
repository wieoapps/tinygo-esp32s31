// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause
// Tables from ESP-IDF (https://github.com/espressif/esp-idf),
// components/esp_wifi/regulatory/esp_wifi_regulatory.c, Copyright 2025-2026
// Espressif Systems (Shanghai) CO LTD: SPDX-License-Identifier: Apache-2.0

package radio

// The Wi-Fi regulatory tables the blob imports by name (regdomain_table,
// regulatory_data): which channels and power each country allows. Ported
// from ESP-IDF's components/esp_wifi/regulatory/esp_wifi_regulatory.c
// (Apache-2.0, ESP-IDF ad20ded62a2d, as tools/fetchblobs.sh fetches it),
// the branch without CONFIG_SOC_WIFI_SUPPORT_5G (the S31 is 2.4 GHz
// only), so WIFI_MAX_REGULATORY_RULE_NUM is 2. regulatory_test.go checks
// these bytes against the C, compiled on the host.
//
// The layouts are esp_wifi_types_generic.h's for ilp32: wifi_regdomain_t is
// 3 bytes (cn[2], regulatory_type), wifi_regulatory_t 10 (n_reg_rules, a
// pad byte, two 4-byte wifi_reg_rule_t). A rule's bit-fields are one
// uint16, low bits first: max_bandwidth:3 (1 20 MHz, 2 40 MHz),
// max_eirp:6 (dBm), is_dfs:1, reserved:6.
//
// C names: TinyGo makes every Go global internal (//go:linkname on a
// global doesn't survive its link step), so each table has a section of
// its own and target/esp32s31-radio.ld puts the C name at that section's
// start, in flash (nothing writes them), with an ASSERT that the table is
// there whenever the blob's regdomain code is linked. keepRegulatory
// (from wifiInit) keeps the Go tables from being optimised away.

type regDomain struct {
	cn  [2]byte
	typ uint8
}

type regRule struct {
	start, end uint8
	bits       uint16 // max_bandwidth | max_eirp<<3 | is_dfs<<9
}

type regulatory struct {
	n     uint8
	rules [2]regRule
}

// Regulatory types (esp_wifi_regulatory_type_t), the index into
// regulatoryData.
const (
	regDEFAULT = iota
	regCE
	regACMA
	regANATEL
	regISED
	regSRRC
	regOFCA
	regWPC
	regMIC
	regKCC
	regIFETEL
	regRCM
	regNCC
	regFCC
	regGT
	regKE
	regKP
	regMY
	regPK
	regTG
	regMAX
)

// regdomainTable is regdomain_table: country code -> regulatory type, the
// last row a sentinel.
//
//go:section .rodata.regdomain_table
var regdomainTable = [184]regDomain{
	{[2]byte{'0', '1'}, regDEFAULT},
	{[2]byte{'E', 'U'}, regIFETEL},
	{[2]byte{'A', 'D'}, regIFETEL},
	{[2]byte{'A', 'E'}, regIFETEL},
	{[2]byte{'A', 'F'}, regIFETEL},
	{[2]byte{'A', 'I'}, regIFETEL},
	{[2]byte{'A', 'L'}, regIFETEL},
	{[2]byte{'A', 'M'}, regIFETEL},
	{[2]byte{'A', 'N'}, regIFETEL},
	{[2]byte{'A', 'R'}, regIFETEL},
	{[2]byte{'A', 'S'}, regFCC},
	{[2]byte{'A', 'T'}, regIFETEL},
	{[2]byte{'A', 'U'}, regRCM},
	{[2]byte{'A', 'W'}, regIFETEL},
	{[2]byte{'A', 'Z'}, regIFETEL},
	{[2]byte{'B', 'A'}, regIFETEL},
	{[2]byte{'B', 'B'}, regIFETEL},
	{[2]byte{'B', 'D'}, regIFETEL},
	{[2]byte{'B', 'E'}, regIFETEL},
	{[2]byte{'B', 'F'}, regIFETEL},
	{[2]byte{'B', 'G'}, regIFETEL},
	{[2]byte{'B', 'H'}, regIFETEL},
	{[2]byte{'B', 'L'}, regIFETEL},
	{[2]byte{'B', 'M'}, regFCC},
	{[2]byte{'B', 'N'}, regIFETEL},
	{[2]byte{'B', 'O'}, regIFETEL},
	{[2]byte{'B', 'R'}, regNCC},
	{[2]byte{'B', 'S'}, regIFETEL},
	{[2]byte{'B', 'T'}, regIFETEL},
	{[2]byte{'B', 'W'}, regIFETEL},
	{[2]byte{'B', 'Y'}, regIFETEL},
	{[2]byte{'B', 'Z'}, regNCC},
	{[2]byte{'C', 'A'}, regRCM},
	{[2]byte{'C', 'F'}, regIFETEL},
	{[2]byte{'C', 'H'}, regIFETEL},
	{[2]byte{'C', 'I'}, regIFETEL},
	{[2]byte{'C', 'L'}, regIFETEL},
	{[2]byte{'C', 'N'}, regIFETEL},
	{[2]byte{'C', 'O'}, regIFETEL},
	{[2]byte{'C', 'R'}, regRCM},
	{[2]byte{'C', 'U'}, regKCC},
	{[2]byte{'C', 'X'}, regIFETEL},
	{[2]byte{'C', 'Y'}, regIFETEL},
	{[2]byte{'C', 'Z'}, regIFETEL},
	{[2]byte{'D', 'E'}, regIFETEL},
	{[2]byte{'D', 'K'}, regIFETEL},
	{[2]byte{'D', 'M'}, regFCC},
	{[2]byte{'D', 'O'}, regFCC},
	{[2]byte{'D', 'Z'}, regIFETEL},
	{[2]byte{'E', 'C'}, regNCC},
	{[2]byte{'E', 'E'}, regIFETEL},
	{[2]byte{'E', 'G'}, regIFETEL},
	{[2]byte{'E', 'S'}, regIFETEL},
	{[2]byte{'E', 'T'}, regIFETEL},
	{[2]byte{'F', 'I'}, regIFETEL},
	{[2]byte{'F', 'M'}, regFCC},
	{[2]byte{'F', 'O'}, regIFETEL},
	{[2]byte{'F', 'R'}, regIFETEL},
	{[2]byte{'G', 'B'}, regIFETEL},
	{[2]byte{'G', 'D'}, regFCC},
	{[2]byte{'G', 'E'}, regIFETEL},
	{[2]byte{'G', 'F'}, regIFETEL},
	{[2]byte{'G', 'H'}, regIFETEL},
	{[2]byte{'G', 'I'}, regIFETEL},
	{[2]byte{'G', 'L'}, regIFETEL},
	{[2]byte{'G', 'P'}, regIFETEL},
	{[2]byte{'G', 'R'}, regIFETEL},
	{[2]byte{'G', 'T'}, regGT},
	{[2]byte{'G', 'U'}, regFCC},
	{[2]byte{'G', 'Y'}, regNCC},
	{[2]byte{'H', 'K'}, regRCM},
	{[2]byte{'H', 'N'}, regIFETEL},
	{[2]byte{'H', 'R'}, regIFETEL},
	{[2]byte{'H', 'T'}, regFCC},
	{[2]byte{'H', 'U'}, regIFETEL},
	{[2]byte{'I', 'D'}, regGT},
	{[2]byte{'I', 'E'}, regIFETEL},
	{[2]byte{'I', 'L'}, regIFETEL},
	{[2]byte{'I', 'M'}, regIFETEL},
	{[2]byte{'I', 'N'}, regNCC},
	{[2]byte{'I', 'R'}, regIFETEL},
	{[2]byte{'I', 'S'}, regIFETEL},
	{[2]byte{'I', 'T'}, regIFETEL},
	{[2]byte{'J', 'M'}, regIFETEL},
	{[2]byte{'J', 'O'}, regIFETEL},
	{[2]byte{'J', 'P'}, regMIC},
	{[2]byte{'K', 'E'}, regKE},
	{[2]byte{'K', 'H'}, regIFETEL},
	{[2]byte{'K', 'N'}, regIFETEL},
	{[2]byte{'K', 'P'}, regKP},
	{[2]byte{'K', 'R'}, regKCC},
	{[2]byte{'K', 'W'}, regIFETEL},
	{[2]byte{'K', 'Y'}, regNCC},
	{[2]byte{'K', 'Z'}, regIFETEL},
	{[2]byte{'L', 'B'}, regIFETEL},
	{[2]byte{'L', 'C'}, regIFETEL},
	{[2]byte{'L', 'I'}, regIFETEL},
	{[2]byte{'L', 'K'}, regIFETEL},
	{[2]byte{'L', 'S'}, regIFETEL},
	{[2]byte{'L', 'T'}, regIFETEL},
	{[2]byte{'L', 'U'}, regIFETEL},
	{[2]byte{'L', 'V'}, regIFETEL},
	{[2]byte{'M', 'A'}, regIFETEL},
	{[2]byte{'M', 'C'}, regIFETEL},
	{[2]byte{'M', 'D'}, regIFETEL},
	{[2]byte{'M', 'E'}, regIFETEL},
	{[2]byte{'M', 'F'}, regIFETEL},
	{[2]byte{'M', 'H'}, regFCC},
	{[2]byte{'M', 'K'}, regIFETEL},
	{[2]byte{'M', 'N'}, regIFETEL},
	{[2]byte{'M', 'O'}, regKCC},
	{[2]byte{'M', 'P'}, regFCC},
	{[2]byte{'M', 'Q'}, regIFETEL},
	{[2]byte{'M', 'R'}, regIFETEL},
	{[2]byte{'M', 'T'}, regIFETEL},
	{[2]byte{'M', 'U'}, regIFETEL},
	{[2]byte{'M', 'V'}, regIFETEL},
	{[2]byte{'M', 'W'}, regIFETEL},
	{[2]byte{'M', 'X'}, regIFETEL},
	{[2]byte{'M', 'Y'}, regMY},
	{[2]byte{'N', 'A'}, regIFETEL},
	{[2]byte{'N', 'G'}, regIFETEL},
	{[2]byte{'N', 'I'}, regFCC},
	{[2]byte{'N', 'L'}, regIFETEL},
	{[2]byte{'N', 'O'}, regIFETEL},
	{[2]byte{'N', 'P'}, regIFETEL},
	{[2]byte{'N', 'Z'}, regRCM},
	{[2]byte{'O', 'M'}, regIFETEL},
	{[2]byte{'P', 'A'}, regRCM},
	{[2]byte{'P', 'E'}, regIFETEL},
	{[2]byte{'P', 'F'}, regIFETEL},
	{[2]byte{'P', 'G'}, regIFETEL},
	{[2]byte{'P', 'H'}, regIFETEL},
	{[2]byte{'P', 'K'}, regPK},
	{[2]byte{'P', 'L'}, regIFETEL},
	{[2]byte{'P', 'M'}, regIFETEL},
	{[2]byte{'P', 'R'}, regFCC},
	{[2]byte{'P', 'T'}, regIFETEL},
	{[2]byte{'P', 'W'}, regFCC},
	{[2]byte{'P', 'Y'}, regIFETEL},
	{[2]byte{'Q', 'A'}, regIFETEL},
	{[2]byte{'R', 'E'}, regIFETEL},
	{[2]byte{'R', 'O'}, regIFETEL},
	{[2]byte{'R', 'S'}, regIFETEL},
	{[2]byte{'R', 'U'}, regIFETEL},
	{[2]byte{'R', 'W'}, regIFETEL},
	{[2]byte{'S', 'A'}, regIFETEL},
	{[2]byte{'S', 'E'}, regIFETEL},
	{[2]byte{'S', 'G'}, regKCC},
	{[2]byte{'S', 'I'}, regIFETEL},
	{[2]byte{'S', 'K'}, regIFETEL},
	{[2]byte{'S', 'M'}, regIFETEL},
	{[2]byte{'S', 'N'}, regIFETEL},
	{[2]byte{'S', 'R'}, regIFETEL},
	{[2]byte{'S', 'V'}, regIFETEL},
	{[2]byte{'S', 'X'}, regIFETEL},
	{[2]byte{'S', 'Y'}, regIFETEL},
	{[2]byte{'T', 'C'}, regIFETEL},
	{[2]byte{'T', 'D'}, regIFETEL},
	{[2]byte{'T', 'G'}, regTG},
	{[2]byte{'T', 'H'}, regIFETEL},
	{[2]byte{'T', 'N'}, regIFETEL},
	{[2]byte{'T', 'R'}, regIFETEL},
	{[2]byte{'T', 'T'}, regIFETEL},
	{[2]byte{'T', 'W'}, regNCC},
	{[2]byte{'T', 'Z'}, regIFETEL},
	{[2]byte{'U', 'A'}, regIFETEL},
	{[2]byte{'U', 'G'}, regIFETEL},
	{[2]byte{'U', 'S'}, regFCC},
	{[2]byte{'U', 'Y'}, regIFETEL},
	{[2]byte{'U', 'Z'}, regIFETEL},
	{[2]byte{'V', 'A'}, regIFETEL},
	{[2]byte{'V', 'C'}, regIFETEL},
	{[2]byte{'V', 'E'}, regNCC},
	{[2]byte{'V', 'I'}, regFCC},
	{[2]byte{'V', 'N'}, regKCC},
	{[2]byte{'V', 'U'}, regIFETEL},
	{[2]byte{'W', 'F'}, regIFETEL},
	{[2]byte{'W', 'S'}, regIFETEL},
	{[2]byte{'Y', 'E'}, regIFETEL},
	{[2]byte{'Y', 'T'}, regIFETEL},
	{[2]byte{'Z', 'A'}, regIFETEL},
	{[2]byte{'Z', 'W'}, regIFETEL},
	{[2]byte{'#', '#'}, regMAX},
}

// regulatoryData is regulatory_data, one entry per regulatory type.
//
//go:section .rodata.regulatory_data
var regulatoryData = [20]regulatory{
	regDEFAULT: {1, [2]regRule{{1, 11, 2 | 20<<3}}},
	regCE:      {1, [2]regRule{{1, 13, 2 | 20<<3}}},
	regACMA:    {1, [2]regRule{{1, 13, 2 | 36<<3}}},
	regANATEL:  {1, [2]regRule{{1, 13, 2 | 30<<3}}},
	regISED:    {1, [2]regRule{{1, 13, 2 | 36<<3}}},
	regSRRC:    {1, [2]regRule{{1, 13, 2 | 20<<3}}},
	regOFCA:    {1, [2]regRule{{1, 13, 2 | 36<<3}}},
	regWPC:     {1, [2]regRule{{1, 13, 2 | 30<<3}}},
	regMIC:     {2, [2]regRule{{1, 13, 2 | 20<<3}, {14, 14, 1 | 20<<3}}},
	regKCC:     {1, [2]regRule{{1, 13, 2 | 23<<3}}},
	regIFETEL:  {1, [2]regRule{{1, 13, 2 | 20<<3}}},
	regRCM:     {1, [2]regRule{{1, 13, 2 | 36<<3}}},
	regNCC:     {1, [2]regRule{{1, 13, 2 | 30<<3}}},
	regFCC:     {1, [2]regRule{{1, 11, 2 | 30<<3}}},
	regGT:      {1, [2]regRule{{1, 13, 2 | 26<<3}}},
	regKE:      {1, [2]regRule{{1, 13, 2 | 33<<3}}},
	regKP:      {1, [2]regRule{{1, 13, 1 | 20<<3}}},
	regMY:      {1, [2]regRule{{1, 14, 2 | 26<<3}}},
	regPK:      {1, [2]regRule{{1, 14, 2 | 30<<3}}},
	regTG:      {1, [2]regRule{{1, 13, 2 | 20<<3 | 1<<9}}},
}
