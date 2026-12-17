// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

package radio

import "time"

// HCI is the controller as an HCI transport for a Bluetooth host on core
// 0, such as github.com/wieoapps/tinygo-bluetooth-classic's hci.Host
// (hci.New(radio.HCI{}, keys)): H4 packets, type byte first, through the
// HostTX and HostRX rings. Core 1 must run BTPump as a kernel thread, and
// StartBT must have succeeded.
type HCI struct{}

// Send queues one H4 packet for the controller, waiting while the ring
// is full.
func (HCI) Send(p []byte) error {
	for !BTQueue(p) {
		time.Sleep(time.Millisecond)
	}
	return nil
}

// Recv waits for the next H4 packet from the controller and copies it
// into buf.
func (HCI) Recv(buf []byte) (int, error) {
	for {
		if n := BTRecv(buf); n > 0 {
			return n, nil
		} else if n < 0 {
			return 0, errShortBuffer
		}
		time.Sleep(time.Millisecond)
	}
}

type hciError string

func (e hciError) Error() string { return string(e) }

const errShortBuffer = hciError("radio: HCI packet larger than the buffer")
