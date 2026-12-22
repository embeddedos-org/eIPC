// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
)

// benchConn is an in-memory transport.Connection for endpoint benchmarks.
// Send records nothing and returns nil, so a benchmark measures the
// endpoint's own work rather than socket I/O. Receive cycles through a
// fixed ring of pre-built frames.
type benchConn struct {
	frames []*protocol.Frame
	next   int
}

func (c *benchConn) Send(*protocol.Frame) error { return nil }

func (c *benchConn) Receive() (*protocol.Frame, error) {
	f := c.frames[c.next]
	c.next = (c.next + 1) % len(c.frames)
	return f, nil
}

func (c *benchConn) RemoteAddr() string              { return "bench" }
func (c *benchConn) SetReadDeadline(time.Time) error { return nil }
func (c *benchConn) Close() error                    { return nil }

// captureConn records every frame sent through it.
type captureConn struct {
	benchConn
	sent []*protocol.Frame
}

func (c *captureConn) Send(f *protocol.Frame) error {
	c.sent = append(c.sent, f)
	return nil
}

var benchHMACKey = []byte("bench-secret-key-for-hmac-256bit")

func benchChatMessage() Message {
	return Message{
		Version:    ProtocolVersion,
		Type:       TypeChat,
		Source:     "ebot.client",
		Timestamp:  time.Date(2026, 1, 1, 0, 0, 0, 123456789, time.UTC),
		SessionID:  "tok-abc123",
		RequestID:  "req-1",
		Priority:   PriorityP1,
		Capability: "ai:chat",
		Payload:    []byte(`{"prompt":"hello","max_tokens":64}`),
	}
}

func BenchmarkNewMessage(b *testing.B) {
	payload := []byte(`{"intent":"move_left","confidence":0.91}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = NewMessage(TypeIntent, "eni.min", payload)
	}
}

func BenchmarkRouterDispatch(b *testing.B) {
	router := NewRouter()
	router.Handle(TypeIntent, func(msg Message) (*Message, error) {
		return nil, nil
	})

	msg := Message{
		Version:   ProtocolVersion,
		Type:      TypeIntent,
		Source:    "bench",
		Timestamp: time.Now().UTC(),
		Priority:  PriorityP0,
		Payload:   []byte(`{"intent":"test"}`),
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = router.Dispatch(msg)
	}
}

func BenchmarkRouterDispatchBatch(b *testing.B) {
	router := NewRouter()
	router.Handle(TypeIntent, func(msg Message) (*Message, error) {
		return nil, nil
	})
	router.Handle(TypeHeartbeat, func(msg Message) (*Message, error) {
		return nil, nil
	})

	msgs := []Message{
		{Type: TypeIntent, Priority: PriorityP2, Payload: []byte(`{}`)},
		{Type: TypeHeartbeat, Priority: PriorityP0, Payload: []byte(`{}`)},
		{Type: TypeIntent, Priority: PriorityP1, Payload: []byte(`{}`)},
		{Type: TypeHeartbeat, Priority: PriorityP3, Payload: []byte(`{}`)},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		router.DispatchBatch(msgs)
	}
}

func BenchmarkMsgTypeToByte(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		MsgTypeToByte(TypeIntent)
		MsgTypeToByte(TypeChat)
		MsgTypeToByte(TypeAck)
	}
}

func BenchmarkClientEndpointSend(b *testing.B) {
	ep := NewClientEndpoint(&benchConn{}, protocol.DefaultCodec(), benchHMACKey, "tok-abc123")
	msg := benchChatMessage()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ep.Send(msg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkServerEndpointSend(b *testing.B) {
	ep := NewServerEndpoint(&benchConn{}, protocol.DefaultCodec(), benchHMACKey)
	msg := benchChatMessage()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := ep.Send(msg); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkServerEndpointReceive measures the full receive path of a
// server endpoint with a bound peer: HMAC verification, header decode,
// replay check and identity binding. The frames are signed by a real
// ClientEndpoint. The replay tracker rejects a repeated sequence number,
// so it is reset (outside the timed region) each time the ring of frames
// wraps around.
func BenchmarkServerEndpointReceive(b *testing.B) {
	const ringSize = 1024

	codec := protocol.DefaultCodec()
	capture := &captureConn{}
	client := NewClientEndpoint(capture, codec, benchHMACKey, "tok-abc123")
	msg := benchChatMessage()
	for i := 0; i < ringSize; i++ {
		if err := client.Send(msg); err != nil {
			b.Fatal(err)
		}
	}

	conn := &benchConn{frames: capture.sent}
	ep := NewServerEndpoint(conn, codec, benchHMACKey)
	ep.BindPeer(&AuthenticatedPeer{
		ServiceID:    "ebot.client",
		SessionToken: "tok-abc123",
		Capabilities: []string{"ai:chat", "ai:complete", "tool:read"},
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i > 0 && i%ringSize == 0 {
			b.StopTimer()
			ep.replay.Reset()
			b.StartTimer()
		}
		if _, err := ep.Receive(); err != nil {
			b.Fatal(err)
		}
	}
}
