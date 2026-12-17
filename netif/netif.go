// Copyright (c) 2026, Wieo AB
// SPDX-License-Identifier: BSD-3-Clause

//go:build esp32s31

// Package netif is the S31's Wi-Fi as a network device for lneto, shaped
// like the Pico W's CYW43439 driver (github.com/soypat/cyw43439): the same
// method names and meanings as cyw43439.Device's (RecvEthHandle, PollOne,
// SendEth, HardwareAddr6, Join), on top of the radio package's rings to
// core 1. It runs on core 0, in goroutines.
package netif

import (
	"errors"
	"time"

	"github.com/wieoapps/tinygo-esp32s31/radio"
)

// MaxFrameSize is the largest Ethernet frame sent or received.
const MaxFrameSize = 1536

// Device is the station interface. One goroutine at a time may use it
// (hold a mutex around PollOne and SendEth, as for the CYW43439).
type Device struct {
	rx  func(pkt []byte)
	buf [MaxFrameSize]byte
	// The access point (StartAP): its clients' handler and how far into
	// radio's ring of their comings and goings it has read.
	apClient func(mac [6]byte, joined bool)
	apSeen   uint32
}

// New returns the station; radio.Start and radio.StartStation run on
// core 1 (its Join waits for them).
func New() *Device { return &Device{} }

// HardwareAddr6 is the station's MAC address.
func (d *Device) HardwareAddr6() ([6]byte, error) {
	m := radio.MAC() // the station's is the base MAC (read_mac)
	if radio.APMode() {
		m[5]++ // the access point's: the base MAC + 1, as read_mac gives the blob
	}
	return m, nil
}

// RecvEthHandle sets the function PollOne hands received frames to. The
// frame is only valid during the call.
func (d *Device) RecvEthHandle(handler func(pkt []byte)) { d.rx = handler }

// PollOne hands one received frame, if one waits, to the handler and
// reports whether there was one.
func (d *Device) PollOne() (bool, error) {
	if d.apClient != nil {
		radio.APClients(&d.apSeen, func(c radio.APClient) { d.apClient(c.MAC, c.Joined) })
	}
	n := radio.RecvFrame(d.buf[:])
	if n <= 0 {
		// -1 can't happen: core 1 never queues more than MaxFrameSize.
		return false, nil
	}
	if d.rx != nil {
		d.rx(d.buf[:n])
	}
	return true, nil
}

var (
	errNotJoined = errors.New("not joined")
	errTxFull    = errors.New("send queue full")
	errTooBig    = errors.New("frame too big")
)

// SendEth queues one Ethernet frame for core 1 to send.
func (d *Device) SendEth(pkt []byte) error {
	if len(pkt) > MaxFrameSize {
		return errTooBig
	}
	if radio.APMode() {
		if up, _, _ := radio.APState(); !up {
			return errNotJoined
		}
	} else if !radio.StationLink().Up {
		return errNotJoined
	}
	if !radio.SendFrame(pkt) {
		return errTxFull
	}
	return nil
}

// JoinOptions are the join settings (cyw43439.JoinOptions' passphrase).
type JoinOptions struct {
	Passphrase string
}

// JoinError is a failed join: the blob's disconnect reason
// (wifi_err_reason_t), or its error from the connect call.
type JoinError struct {
	Reason uint8
	Err    int32
}

func (e *JoinError) Error() string {
	switch {
	case e.Err != 0:
		return "connect call failed"
	case e.Reason == reasonNoAP, e.Reason >= 210 && e.Reason <= 212:
		return "network not found"
	case e.Reason == 202, e.Reason == 15, e.Reason == 204:
		return "wrong password (authentication or handshake failed)"
	case e.Reason == 0:
		return "timed out"
	}
	return "disconnected, reason " + itoa(int(e.Reason))
}

const reasonNoAP = 201 // WIFI_REASON_NO_AP_FOUND

// JoinNoNetwork reports whether err is a join that found no access
// point of that name (cyw43439.JoinNoNetwork's meaning): worth trying
// again at once.
func JoinNoNetwork(err error) bool {
	e, ok := err.(*JoinError)
	return ok && e.Err == 0 && (e.Reason == reasonNoAP || e.Reason >= 210 && e.Reason <= 212)
}

// JoinTimeout bounds Join: a scan of all channels and WPA's handshake
// take a few seconds.
var JoinTimeout = 20 * time.Second

// Join joins the network ssid and waits until the station is connected
// (WPA's handshake done) or the blob gives up.
func (d *Device) Join(ssid string, opts JoinOptions) error {
	before := radio.StationLink()
	if before.Up {
		radio.Leave()
		for i := 0; i < 50 && radio.StationLink().Up; i++ {
			time.Sleep(20 * time.Millisecond)
		}
		before = radio.StationLink()
	}
	if !radio.Connect(ssid, opts.Passphrase) {
		return errors.New("bad network name or password, or command queue full")
	}
	end := time.Now().Add(JoinTimeout)
	for time.Now().Before(end) {
		time.Sleep(20 * time.Millisecond)
		l := radio.StationLink()
		if l.Commands > before.Commands && l.ConnectErr != 0 {
			return &JoinError{Err: l.ConnectErr}
		}
		if l.Up && l.Connects > before.Connects {
			return nil
		}
		if l.Disconnects > before.Disconnects {
			// The blob doesn't try again by itself: the caller decides.
			return &JoinError{Reason: l.Reason}
		}
	}
	radio.Leave()
	return &JoinError{}
}

// Leave disconnects from the network.
func (d *Device) Leave() { radio.Leave() }

func itoa(n int) string {
	var b [12]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			return string(b[i:])
		}
	}
}

// StartAP makes the radio an open access point named ssid on channel ch
// (cyw43439.Device.StartAP's meaning), leaving the station, and waits
// until it beacons. Only open networks: pass must be empty.
func (d *Device) StartAP(ssid, pass string, ch uint8) error {
	if pass != "" {
		return errors.New("only an open access point")
	}
	if !radio.StartAP(ssid, ch) {
		return errors.New("bad network name, or command queue full")
	}
	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		time.Sleep(20 * time.Millisecond)
		up, startErr, rxErr := radio.APState()
		if startErr != 0 && startErr != radio.APNotRun {
			return errors.New("access point: start failed, error " + itoa(int(startErr)))
		}
		if rxErr != 0 {
			return errors.New("access point: receive callback failed, error " + itoa(int(rxErr)))
		}
		if up {
			return nil
		}
	}
	return errors.New("access point: didn't start in 10 s")
}

// SetAPClientHandler sets the function told when a client joins or leaves
// the access point; called from PollOne.
func (d *Device) SetAPClientHandler(fn func(mac [6]byte, joined bool)) { d.apClient = fn }

// APBeacons is the CYW43439 driver's count of beacons sent. TODO: the blob
// has no such counter we know of; it always fails.
func (d *Device) APBeacons() (uint32, error) { return 0, errors.New("no beacon count on the S31") }
