// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package protocol_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/core"
	"github.com/embeddedos-org/eipc/protocol"
)

func TestFrameRoundTrip(t *testing.T) {
	codec := protocol.DefaultCodec()

	hdr := protocol.Header{
		ServiceID:     "nia.min",
		SessionID:     "sess-1",
		RequestID:     "req-42",
		Sequence:      1,
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
		Priority:      uint8(core.PriorityP0),
		Capability:    "ui:control",
		PayloadFormat: uint8(core.PayloadJSON),
	}
	hdrBytes, err := codec.Marshal(hdr)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}

	payload := core.IntentEvent{
		Intent:     "move_left",
		Confidence: 0.91,
		SessionID:  "sess-1",
	}
	payloadBytes, err := codec.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	original := &protocol.Frame{
		Version: protocol.ProtocolVersion,
		MsgType: uint8('i'),
		Flags:   0,
		Header:  hdrBytes,
		Payload: payloadBytes,
	}

	var buf bytes.Buffer
	if err := original.Encode(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}

	decoded, err := protocol.Decode(&buf)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if decoded.Version != original.Version {
		t.Errorf("version: got %d, want %d", decoded.Version, original.Version)
	}
	if decoded.MsgType != original.MsgType {
		t.Errorf("msg_type: got %d, want %d", decoded.MsgType, original.MsgType)
	}
	if decoded.Flags != original.Flags {
		t.Errorf("flags: got %d, want %d", decoded.Flags, original.Flags)
	}
	if !bytes.Equal(decoded.Header, original.Header) {
		t.Errorf("header mismatch")
	}
	if !bytes.Equal(decoded.Payload, original.Payload) {
		t.Errorf("payload mismatch")
	}

	var decodedHdr protocol.Header
	if err := codec.Unmarshal(decoded.Header, &decodedHdr); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	if decodedHdr.ServiceID != hdr.ServiceID {
		t.Errorf("header service_id: got %q, want %q", decodedHdr.ServiceID, hdr.ServiceID)
	}
	if decodedHdr.Capability != hdr.Capability {
		t.Errorf("header capability: got %q, want %q", decodedHdr.Capability, hdr.Capability)
	}

	var decodedPayload core.IntentEvent
	if err := codec.Unmarshal(decoded.Payload, &decodedPayload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if decodedPayload.Intent != payload.Intent {
		t.Errorf("payload intent: got %q, want %q", decodedPayload.Intent, payload.Intent)
	}
	if decodedPayload.Confidence != payload.Confidence {
		t.Errorf("payload confidence: got %f, want %f", decodedPayload.Confidence, payload.Confidence)
	}
}

func TestFrameWithHMAC(t *testing.T) {
	frame := &protocol.Frame{
		Version: protocol.ProtocolVersion,
		MsgType: uint8('a'),
		Flags:   protocol.FlagHMAC,
		Header:  []byte(`{"service_id":"test"}`),
		Payload: []byte(`{"status":"ok"}`),
		MAC:     make([]byte, protocol.MACSize),
	}
	for i := range frame.MAC {
		frame.MAC[i] = byte(i)
	}

	var buf bytes.Buffer
	if err := frame.Encode(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}

	decoded, err := protocol.Decode(&buf)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if !bytes.Equal(decoded.MAC, frame.MAC) {
		t.Errorf("MAC mismatch")
	}
}

func TestDecodeBadMagic(t *testing.T) {
	data := make([]byte, protocol.FrameFixedSize)
	data[0] = 0xFF
	_, err := protocol.Decode(bytes.NewReader(data))
	if err == nil {
		t.Error("expected error for bad magic")
	}
}

// decodePreamble builds a 16-byte frame preamble for Decode tests.
func decodePreamble(flags uint8, headerLen, payloadLen uint32) []byte {
	p := make([]byte, protocol.FrameFixedSize)
	binary.BigEndian.PutUint32(p[0:4], protocol.MagicBytes)
	binary.BigEndian.PutUint16(p[4:6], protocol.ProtocolVersion)
	p[6] = 'i'
	p[7] = flags
	binary.BigEndian.PutUint32(p[8:12], headerLen)
	binary.BigEndian.PutUint32(p[12:16], payloadLen)
	return p
}

// Decode's error values, error text and the EOF / unexpected-EOF split
// are part of its contract: callers match on them.
func TestDecodeErrors(t *testing.T) {
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	badVersion := decodePreamble(0, 0, 0)
	badVersion[5] = 2
	mac := make([]byte, protocol.MACSize)

	tests := []struct {
		name    string
		in      []byte
		wantErr error
		wantMsg string
	}{
		{"empty", nil, io.EOF, "read preamble: EOF"},
		{"short preamble", []byte{0x45, 0x49, 0x50}, io.ErrUnexpectedEOF, "read preamble: unexpected EOF"},
		{"bad magic", make([]byte, protocol.FrameFixedSize), protocol.ErrBadMagic, protocol.ErrBadMagic.Error()},
		{"bad version", badVersion, protocol.ErrBadVersion, protocol.ErrBadVersion.Error()},
		{"too large", decodePreamble(0, protocol.MaxFrameSize, 1), protocol.ErrFrameTooLarge, protocol.ErrFrameTooLarge.Error()},
		{"no header", decodePreamble(0, 2, 0), io.EOF, "read header: EOF"},
		{"short header", cat(decodePreamble(0, 2, 0), []byte("h")), io.ErrUnexpectedEOF, "read header: unexpected EOF"},
		{"no payload", cat(decodePreamble(0, 2, 3), []byte("hd")), io.EOF, "read payload: EOF"},
		{"short payload", cat(decodePreamble(0, 0, 3), []byte("pl")), io.ErrUnexpectedEOF, "read payload: unexpected EOF"},
		{"no mac", cat(decodePreamble(protocol.FlagHMAC, 2, 3), []byte("hdpld")), io.EOF, "read mac: EOF"},
		{"short mac", cat(decodePreamble(protocol.FlagHMAC, 0, 0), mac[:5]), io.ErrUnexpectedEOF, "read mac: unexpected EOF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := protocol.Decode(bytes.NewReader(tt.in))
			if f != nil {
				t.Errorf("frame = %+v, want nil", f)
			}
			if err == nil {
				t.Fatalf("err = nil, want %q", tt.wantMsg)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want errors.Is %v", err, tt.wantErr)
			}
			if err.Error() != tt.wantMsg {
				t.Errorf("err text = %q, want %q", err.Error(), tt.wantMsg)
			}
		})
	}
}

// Empty fields decode as nil, and each decoded field has cap == len so
// appending to one can never overwrite another.
func TestDecodeFieldShapes(t *testing.T) {
	f, err := protocol.Decode(bytes.NewReader(decodePreamble(0, 0, 0)))
	if err != nil {
		t.Fatalf("decode empty frame: %v", err)
	}
	if f.Header != nil || f.Payload != nil || f.MAC != nil {
		t.Errorf("empty frame: Header=%v Payload=%v MAC=%v, want all nil", f.Header, f.Payload, f.MAC)
	}

	mac := bytes.Repeat([]byte{0xAA}, protocol.MACSize)
	in := bytes.Join([][]byte{decodePreamble(protocol.FlagHMAC, 2, 3), []byte("hdpld"), mac, []byte("trailing")}, nil)
	f, err = protocol.Decode(bytes.NewReader(in))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(f.Header) != "hd" || string(f.Payload) != "pld" || !bytes.Equal(f.MAC, mac) {
		t.Fatalf("decoded Header=%q Payload=%q MAC=%x", f.Header, f.Payload, f.MAC)
	}
	for name, field := range map[string][]byte{"Header": f.Header, "Payload": f.Payload, "MAC": f.MAC} {
		if cap(field) != len(field) {
			t.Errorf("%s: cap = %d, len = %d, want equal", name, cap(field), len(field))
		}
	}
	_ = append(f.Header, 'X', 'X', 'X')
	_ = append(f.Payload, 'Y')
	if string(f.Payload) != "pld" || !bytes.Equal(f.MAC, mac) {
		t.Errorf("append to a field changed a neighbour: Payload=%q MAC=%x", f.Payload, f.MAC)
	}

	f, err = protocol.Decode(bytes.NewReader(bytes.Join([][]byte{decodePreamble(protocol.FlagHMAC, 0, 0), mac}, nil)))
	if err != nil {
		t.Fatalf("decode MAC-only frame: %v", err)
	}
	if f.Header != nil || f.Payload != nil || !bytes.Equal(f.MAC, mac) {
		t.Errorf("MAC-only frame: Header=%v Payload=%v MAC=%x", f.Header, f.Payload, f.MAC)
	}
}
