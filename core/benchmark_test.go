// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"sync"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
)

func BenchmarkNewMessage(b *testing.B) {
	payload := []byte(`{"intent":"move_left","confidence":0.91}`)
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

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		router.DispatchBatch(msgs)
	}
}

func BenchmarkMsgTypeToByte(b *testing.B) {
	for i := 0; i < b.N; i++ {
		MsgTypeToByte(TypeIntent)
		MsgTypeToByte(TypeChat)
		MsgTypeToByte(TypeAck)
	}
}

// slowSendConn is an in-memory transport.Connection whose Send occupies
// the caller for a fixed time, standing in for a socket write to a slow
// peer.
type slowSendConn struct {
	delay time.Duration
}

func (c *slowSendConn) Send(*protocol.Frame) error {
	for start := time.Now(); time.Since(start) < c.delay; {
	}
	return nil
}

func (c *slowSendConn) Receive() (*protocol.Frame, error) { select {} }
func (c *slowSendConn) RemoteAddr() string                { return "bench" }
func (c *slowSendConn) SetReadDeadline(time.Time) error   { return nil }
func (c *slowSendConn) Close() error                      { return nil }

// BenchmarkServerEndpointValidateCapabilityDuringSend measures
// ValidateCapability, called from the receive loop for every message,
// while another goroutine keeps sending on the same endpoint through a
// connection whose Send takes 20us.
func BenchmarkServerEndpointValidateCapabilityDuringSend(b *testing.B) {
	ep := NewServerEndpoint(&slowSendConn{delay: 20 * time.Microsecond}, protocol.DefaultCodec(), []byte("bench-secret-key-for-hmac-256bit"))
	ep.SetPeerCapabilities([]string{"ai:chat", "ai:complete", "tool:read"})
	msg := Message{
		Version:   ProtocolVersion,
		Type:      TypeAck,
		Source:    "eipc-server",
		Timestamp: time.Now().UTC(),
		Priority:  PriorityP0,
		Payload:   []byte(`{"status":"ok"}`),
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := ep.Send(msg); err != nil {
				b.Error(err)
				return
			}
		}
	}()

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if err := ep.ValidateCapability("tool:read"); err != nil {
				b.Error(err)
				return
			}
		}
	})
	b.StopTimer()
	close(stop)
	wg.Wait()
}
