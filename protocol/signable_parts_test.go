// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package protocol_test

import (
	"bytes"
	"testing"

	"github.com/embeddedos-org/eipc/protocol"
)

// TestSignablePartsMatchesSignableBytes checks that the parts, joined in
// order, are exactly SignableBytes, including the nil result for frames
// over MaxFrameSize.
func TestSignablePartsMatchesSignableBytes(t *testing.T) {
	max := int(protocol.MaxFrameSize)
	cases := []struct {
		name            string
		headerLen       int
		payloadLen      int
		wantNilSignable bool
	}{
		{"empty", 0, 0, false},
		{"header only", 7, 0, false},
		{"payload only", 0, 9, false},
		{"both", 40, 1024, false},
		{"exactly max", 100, max - 100, false},
		{"one over max", 100, max - 99, true},
		{"payload over max", 0, max + 1, true},
	}
	for _, tc := range cases {
		f := &protocol.Frame{
			Version: protocol.ProtocolVersion,
			MsgType: 'i',
			Flags:   protocol.FlagHMAC,
			Header:  bytes.Repeat([]byte{0xa1}, tc.headerLen),
			Payload: bytes.Repeat([]byte{0xb2}, tc.payloadLen),
		}
		want := f.SignableBytes()
		parts := f.SignableParts()
		if tc.wantNilSignable {
			if want != nil || parts != nil {
				t.Errorf("%s: SignableBytes nil = %v, SignableParts nil = %v, want both nil",
					tc.name, want == nil, parts == nil)
			}
			continue
		}
		if got := bytes.Join(parts, nil); !bytes.Equal(got, want) {
			t.Errorf("%s: joined SignableParts differ from SignableBytes", tc.name)
		}
	}
}
