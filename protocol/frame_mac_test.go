package protocol

import (
	"bytes"
	"errors"
	"testing"
)

// A frame that sets FlagHMAC must carry exactly MACSize bytes of MAC.
// Encode used to write the flag but silently drop a missing or wrong-size
// MAC, so the decoder read the first MACSize bytes of the next frame as
// this frame's MAC and lost sync with the stream.
func TestEncodeRejectsFlagHMACWithoutValidMAC(t *testing.T) {
	for _, mac := range [][]byte{nil, make([]byte, MACSize-1), make([]byte, MACSize+1)} {
		var buf bytes.Buffer
		f := &Frame{Version: ProtocolVersion, Flags: FlagHMAC, Header: []byte("h"), Payload: []byte("p"), MAC: mac}
		err := f.Encode(&buf)
		if !errors.Is(err, ErrBadMAC) {
			t.Fatalf("MAC len %d: Encode error = %v, want ErrBadMAC", len(mac), err)
		}
		if buf.Len() != 0 {
			t.Fatalf("MAC len %d: Encode wrote %d bytes before failing", len(mac), buf.Len())
		}
	}
}

// Two frames written back to back must decode back to back.
func TestEncodeDecodeStreamStaysInSync(t *testing.T) {
	var buf bytes.Buffer
	first := &Frame{Version: ProtocolVersion, Flags: FlagHMAC, Header: []byte("h1"), Payload: []byte("p1"), MAC: bytes.Repeat([]byte{0xAA}, MACSize)}
	second := &Frame{Version: ProtocolVersion, Header: []byte("h2"), Payload: []byte("p2")}
	if err := first.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	if err := second.Encode(&buf); err != nil {
		t.Fatal(err)
	}
	for i, want := range []*Frame{first, second} {
		got, err := Decode(&buf)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if !bytes.Equal(got.Header, want.Header) || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("frame %d decoded as header=%q payload=%q", i, got.Header, got.Payload)
		}
	}
}

// Without FlagHMAC the MAC field is ignored, as before.
func TestEncodeIgnoresMACWithoutFlag(t *testing.T) {
	var buf bytes.Buffer
	f := &Frame{Version: ProtocolVersion, Header: []byte("h"), MAC: []byte{1, 2, 3}}
	if err := f.Encode(&buf); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if buf.Len() != FrameFixedSize+1 {
		t.Fatalf("wrote %d bytes, want %d", buf.Len(), FrameFixedSize+1)
	}
}
