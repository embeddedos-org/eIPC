// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package transport

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
)

func TestConnWrapperSetReadDeadline(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverWrapper := NewConnWrapper(server)
	clientWrapper := NewConnWrapper(client)

	// A live deadline still lets a frame through.
	if err := serverWrapper.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	sent := &protocol.Frame{
		Version: protocol.ProtocolVersion,
		MsgType: 'a',
		Header:  []byte("{}"),
		Payload: []byte("hello"),
	}
	errCh := make(chan error, 1)
	go func() { errCh <- clientWrapper.Send(sent) }()
	recv, err := serverWrapper.Receive()
	if err != nil {
		t.Fatalf("Receive with live deadline: %v", err)
	}
	if string(recv.Payload) != "hello" {
		t.Errorf("expected payload %q, got %q", "hello", recv.Payload)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("Send: %v", err)
	}

	// A deadline already in the past: Receive must fail fast with a
	// timeout instead of blocking until the peer speaks.
	if err := serverWrapper.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	start := time.Now()
	_, err = serverWrapper.Receive()
	if err == nil {
		t.Fatal("expected Receive to fail past its read deadline")
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("Receive blocked %v past an expired deadline", time.Since(start))
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Errorf("expected a timeout error, got %T: %v", err, err)
	}
}

// A frame whose header and payload together are exactly
// protocol.MaxFrameSize is valid: Frame.Encode accepts it and
// protocol.Decode accepts it. On the wire it is that plus the 16-byte
// preamble and the 32-byte MAC, so the length-prefix check in Receive
// must allow for both or the peer can never read a frame Send wrote.
func TestConnWrapperMaxSizeFrameRoundTrip(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverWrapper := NewConnWrapper(server)
	clientWrapper := NewConnWrapper(client)

	header := []byte("{}")
	mac := make([]byte, protocol.MACSize)
	for i := range mac {
		mac[i] = byte(i)
	}
	sent := &protocol.Frame{
		Version: protocol.ProtocolVersion,
		MsgType: 'c',
		Flags:   protocol.FlagHMAC,
		Header:  header,
		Payload: make([]byte, int(protocol.MaxFrameSize)-len(header)),
		MAC:     mac,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- clientWrapper.Send(sent) }()

	if err := serverWrapper.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	recv, err := serverWrapper.Receive()
	if err != nil {
		// Unblock the sender, which is still writing into the pipe.
		client.Close()
		<-errCh
		t.Fatalf("Receive of a max-size frame: %v", err)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(recv.Payload) != len(sent.Payload) {
		t.Errorf("payload length = %d, want %d", len(recv.Payload), len(sent.Payload))
	}
	if string(recv.MAC) != string(mac) {
		t.Errorf("MAC not carried through")
	}
}

// A length prefix larger than the biggest encodable frame is still
// refused before anything is allocated for it.
func TestConnWrapperRejectsOversizedLengthPrefix(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	serverWrapper := NewConnWrapper(server)

	maxWire := uint32(protocol.FrameFixedSize) + protocol.MaxFrameSize + uint32(protocol.MACSize)
	go func() {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], maxWire+1)
		_, _ = client.Write(lenBuf[:])
	}()

	if err := serverWrapper.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	_, err := serverWrapper.Receive()
	if err == nil || !strings.Contains(err.Error(), "frame too large") {
		t.Fatalf("expected a frame too large error, got %v", err)
	}
}

// Send's wire bytes are a 4-byte big-endian length followed by exactly
// what Frame.Encode writes.
func TestConnWrapperSendWireBytes(t *testing.T) {
	frames := []*protocol.Frame{
		{Version: protocol.ProtocolVersion, MsgType: 'a'},
		{Version: protocol.ProtocolVersion, MsgType: 'i', Header: []byte("{}"), Payload: []byte("hello")},
		{Version: protocol.ProtocolVersion, MsgType: 'c', Flags: protocol.FlagHMAC, Header: []byte("{}"), Payload: []byte("signed"), MAC: bytes.Repeat([]byte{0x5A}, protocol.MACSize)},
		// FlagHMAC with a short MAC: Encode writes no MAC at all.
		{Version: protocol.ProtocolVersion, MsgType: 'c', Flags: protocol.FlagHMAC, Payload: []byte("x"), MAC: []byte{1, 2, 3}},
		{Version: protocol.ProtocolVersion, MsgType: 'd', Payload: make([]byte, 64<<10)},
	}
	for i, frame := range frames {
		var enc bytes.Buffer
		if err := frame.Encode(&enc); err != nil {
			t.Fatalf("frame %d: Encode: %v", i, err)
		}
		want := make([]byte, 4, 4+enc.Len())
		binary.BigEndian.PutUint32(want, uint32(enc.Len()))
		want = append(want, enc.Bytes()...)

		server, client := net.Pipe()
		got := make(chan []byte, 1)
		go func() {
			b, _ := io.ReadAll(server)
			got <- b
		}()
		if err := NewConnWrapper(client).Send(frame); err != nil {
			t.Fatalf("frame %d: Send: %v", i, err)
		}
		client.Close()
		if b := <-got; !bytes.Equal(b, want) {
			t.Errorf("frame %d: wire bytes differ: got %d bytes, want %d", i, len(b), len(want))
		}
		server.Close()
	}
}

// failingConn accepts the first limit bytes written to it, then fails.
type failingConn struct {
	net.Conn
	limit   int
	written int
	writes  int
}

var errWriteFailed = errors.New("write failed")

func (c *failingConn) Write(p []byte) (int, error) {
	c.writes++
	room := c.limit - c.written
	if room >= len(p) {
		c.written += len(p)
		return len(p), nil
	}
	if room < 0 {
		room = 0
	}
	c.written += room
	return room, errWriteFailed
}

// A write failure inside the length prefix is reported as "write
// length", one after it as "write frame", and an oversized frame fails
// before anything is written.
func TestConnWrapperSendErrors(t *testing.T) {
	frame := &protocol.Frame{Version: protocol.ProtocolVersion, MsgType: 'i', Header: []byte("{}"), Payload: []byte("hello")}
	tests := []struct {
		limit int
		want  string
	}{
		{0, "write length: write failed"},
		{2, "write length: write failed"},
		{4, "write frame: write failed"},
		{10, "write frame: write failed"},
	}
	for _, tt := range tests {
		conn := &failingConn{limit: tt.limit}
		err := NewConnWrapper(conn).Send(frame)
		if err == nil || err.Error() != tt.want || !errors.Is(err, errWriteFailed) {
			t.Errorf("limit %d: err = %v, want %q", tt.limit, err, tt.want)
		}
	}

	oversized := &protocol.Frame{Version: protocol.ProtocolVersion, Header: []byte("h"), Payload: make([]byte, int(protocol.MaxFrameSize))}
	conn := &failingConn{limit: 1 << 30}
	err := NewConnWrapper(conn).Send(oversized)
	if !errors.Is(err, protocol.ErrFrameTooLarge) || err.Error() != "encode frame: "+protocol.ErrFrameTooLarge.Error() {
		t.Errorf("oversized: err = %v, want encode frame: %v", err, protocol.ErrFrameTooLarge)
	}
	if conn.writes != 0 {
		t.Errorf("oversized: %d writes, want 0", conn.writes)
	}
}
