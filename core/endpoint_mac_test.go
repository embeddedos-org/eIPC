// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
	"github.com/embeddedos-org/eipc/security/integrity"
)

// loopConn is an in-memory transport.Connection: Send stores the frame
// as-is (no encoding) and Receive returns the stored frame. It lets the
// tests inspect the exact MAC an endpoint computed and feed an endpoint
// frames that the wire codec would refuse to carry.
type loopConn struct {
	frame *protocol.Frame
}

func (c *loopConn) Send(frame *protocol.Frame) error {
	c.frame = frame
	return nil
}

func (c *loopConn) Receive() (*protocol.Frame, error) {
	return c.frame, nil
}

func (c *loopConn) RemoteAddr() string                { return "loop" }
func (c *loopConn) SetReadDeadline(_ time.Time) error { return nil }
func (c *loopConn) Close() error                      { return nil }

var macTestKey = []byte("mac-test-key-32-bytes-long-abcd!")

func macTestMessage(payload []byte) Message {
	return Message{
		Version:   ProtocolVersion,
		Type:      TypeIntent,
		Source:    "mac.test",
		Timestamp: time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC),
		RequestID: "req-mac",
		Payload:   payload,
	}
}

// TestEndpointSendMACCoversSignableBytes pins the MAC that Send attaches:
// HMAC-SHA256 under the endpoint key over exactly Frame.SignableBytes().
func TestEndpointSendMACCoversSignableBytes(t *testing.T) {
	for _, size := range []int{0, 1, 1024, 64 << 10} {
		payload := bytes.Repeat([]byte{0x5a}, size)
		conn := &loopConn{}
		senders := map[string]Endpoint{
			"client": NewClientEndpoint(conn, protocol.DefaultCodec(), macTestKey, "sess"),
			"server": NewServerEndpoint(conn, protocol.DefaultCodec(), macTestKey),
		}
		for name, ep := range senders {
			if err := ep.Send(macTestMessage(payload)); err != nil {
				t.Fatalf("%s size %d: send: %v", name, size, err)
			}
			want := integrity.Sign(macTestKey, conn.frame.SignableBytes())
			if !bytes.Equal(conn.frame.MAC, want) {
				t.Fatalf("%s size %d: MAC = %x, want %x", name, size, conn.frame.MAC, want)
			}
		}
	}
}

// TestEndpointReceiveVerifiesSignableBytes checks that Receive accepts a
// MAC over SignableBytes and rejects the frame once any covered byte or
// the MAC itself changes.
func TestEndpointReceiveVerifiesSignableBytes(t *testing.T) {
	conn := &loopConn{}
	sender := NewClientEndpoint(conn, protocol.DefaultCodec(), macTestKey, "sess")
	receiver := NewClientEndpoint(conn, protocol.DefaultCodec(), macTestKey, "sess")

	if err := sender.Send(macTestMessage([]byte(`{"k":"v"}`))); err != nil {
		t.Fatalf("send: %v", err)
	}
	got, err := receiver.Receive()
	if err != nil {
		t.Fatalf("receive of a validly signed frame: %v", err)
	}
	if string(got.Payload) != `{"k":"v"}` {
		t.Fatalf("payload = %q", got.Payload)
	}

	tamper := []struct {
		name string
		fn   func(f *protocol.Frame)
	}{
		{"msg type", func(f *protocol.Frame) { f.MsgType ^= 1 }},
		{"version", func(f *protocol.Frame) { f.Version ^= 1 }},
		{"header", func(f *protocol.Frame) { f.Header[0] ^= 1 }},
		{"payload", func(f *protocol.Frame) { f.Payload[0] ^= 1 }},
		{"payload length", func(f *protocol.Frame) { f.Payload = f.Payload[:len(f.Payload)-1] }},
		{"mac", func(f *protocol.Frame) { f.MAC[0] ^= 1 }},
	}
	for _, tc := range tamper {
		if err := sender.Send(macTestMessage([]byte(`{"k":"v"}`))); err != nil {
			t.Fatalf("send: %v", err)
		}
		tc.fn(conn.frame)
		if _, err := receiver.Receive(); !errors.Is(err, ErrIntegrity) {
			t.Errorf("tampered %s: err = %v, want ErrIntegrity", tc.name, err)
		}
	}
}

// oversizeFrame returns a frame whose header plus payload exceed
// protocol.MaxFrameSize, so Frame.SignableBytes returns nil for it.
func oversizeFrame(t *testing.T) *protocol.Frame {
	t.Helper()
	conn := &loopConn{}
	ep := NewClientEndpoint(conn, protocol.DefaultCodec(), macTestKey, "sess")
	if err := ep.Send(macTestMessage(make([]byte, protocol.MaxFrameSize))); err != nil {
		t.Fatalf("send oversize: %v", err)
	}
	if conn.frame.SignableBytes() != nil {
		t.Fatal("test setup: SignableBytes of an oversize frame is not nil")
	}
	return conn.frame
}

// TestEndpointOversizeFrameMACIsOverEmptyInput pins existing behavior for
// frames larger than protocol.MaxFrameSize: SignableBytes returns nil for
// them, so Send signs, and Receive verifies against, the HMAC of empty
// input. The wire codec refuses such frames, so this is only reachable
// through a Connection that does not encode.
func TestEndpointOversizeFrameMACIsOverEmptyInput(t *testing.T) {
	emptyMAC := integrity.Sign(macTestKey, nil)

	frame := oversizeFrame(t)
	if !bytes.Equal(frame.MAC, emptyMAC) {
		t.Fatalf("oversize Send MAC = %x, want HMAC of empty input %x", frame.MAC, emptyMAC)
	}

	receivers := map[string]func(conn *loopConn) Endpoint{
		"client": func(conn *loopConn) Endpoint {
			return NewClientEndpoint(conn, protocol.DefaultCodec(), macTestKey, "sess")
		},
		"server": func(conn *loopConn) Endpoint {
			return NewServerEndpoint(conn, protocol.DefaultCodec(), macTestKey)
		},
	}
	for name, newEP := range receivers {
		frame := oversizeFrame(t)
		if _, err := newEP(&loopConn{frame: frame}).Receive(); err != nil {
			t.Errorf("%s: oversize frame with empty-input MAC: err = %v, want nil", name, err)
		}

		frame = oversizeFrame(t)
		frame.MAC = integrity.Sign(macTestKey, append(append([]byte{}, frame.Header...), frame.Payload...))
		if _, err := newEP(&loopConn{frame: frame}).Receive(); !errors.Is(err, ErrIntegrity) {
			t.Errorf("%s: oversize frame with content MAC: err = %v, want ErrIntegrity", name, err)
		}
	}
}

func BenchmarkEndpointSendReceiveHMAC(b *testing.B) {
	for _, bs := range []struct {
		name string
		size int
	}{
		{"1KB", 1 << 10},
		{"64KB", 64 << 10},
	} {
		b.Run(bs.name, func(b *testing.B) {
			conn := &loopConn{}
			sender := NewClientEndpoint(conn, protocol.DefaultCodec(), macTestKey, "sess")
			receiver := NewClientEndpoint(conn, protocol.DefaultCodec(), macTestKey, "sess")
			msg := macTestMessage(bytes.Repeat([]byte{0x5a}, bs.size))
			b.SetBytes(int64(bs.size))
			b.ReportAllocs()
			for b.Loop() {
				if err := sender.Send(msg); err != nil {
					b.Fatal(err)
				}
				if _, err := receiver.Receive(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
