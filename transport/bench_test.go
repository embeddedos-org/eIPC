// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package transport

import (
	"encoding/binary"
	"io"
	"net"
	"testing"

	"github.com/embeddedos-org/eipc/protocol"
)

var benchHeader = []byte(`{"service_id":"eni.min","session_id":"sess-1","request_id":"req-1","sequence":1,"timestamp":"2026-01-01T00:00:00Z","priority":0}`)

// benchPayloadSizes covers a small control message, a typical message
// and the largest payload that fits next to benchHeader.
var benchPayloadSizes = []struct {
	name string
	size int
}{
	{"64B", 64},
	{"4KB", 4 << 10},
	{"1MB", int(protocol.MaxFrameSize) - len(benchHeader)},
}

func benchFrame(payloadSize int) *protocol.Frame {
	return &protocol.Frame{
		Version: protocol.ProtocolVersion,
		MsgType: 'i',
		Flags:   protocol.FlagHMAC,
		Header:  benchHeader,
		Payload: make([]byte, payloadSize),
		MAC:     make([]byte, protocol.MACSize),
	}
}

// BenchmarkConnWrapperSend measures Send over net.Pipe while a
// goroutine drains the other end.
func BenchmarkConnWrapperSend(b *testing.B) {
	for _, sz := range benchPayloadSizes {
		b.Run(sz.name, func(b *testing.B) {
			server, client := net.Pipe()
			done := make(chan struct{})
			go func() {
				_, _ = io.Copy(io.Discard, server)
				close(done)
			}()
			w := NewConnWrapper(client)
			frame := benchFrame(sz.size)

			b.SetBytes(int64(len(frame.Header) + len(frame.Payload)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := w.Send(frame); err != nil {
					b.Fatalf("Send: %v", err)
				}
			}
			b.StopTimer()
			client.Close()
			<-done
			server.Close()
		})
	}
}

// BenchmarkConnWrapperReceive measures Receive over net.Pipe while a
// goroutine keeps writing one pre-encoded, length-prefixed frame.
func BenchmarkConnWrapperReceive(b *testing.B) {
	for _, sz := range benchPayloadSizes {
		b.Run(sz.name, func(b *testing.B) {
			frame := benchFrame(sz.size)
			var enc limitedBuffer
			if err := frame.Encode(&enc); err != nil {
				b.Fatalf("Encode: %v", err)
			}
			wire := make([]byte, 4+len(enc.Bytes()))
			binary.BigEndian.PutUint32(wire[:4], uint32(len(enc.Bytes())))
			copy(wire[4:], enc.Bytes())

			server, client := net.Pipe()
			done := make(chan struct{})
			go func() {
				defer close(done)
				for {
					if _, err := client.Write(wire); err != nil {
						return
					}
				}
			}()
			r := NewConnWrapper(server)

			b.SetBytes(int64(len(frame.Header) + len(frame.Payload)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := r.Receive(); err != nil {
					b.Fatalf("Receive: %v", err)
				}
			}
			b.StopTimer()
			server.Close()
			<-done
			client.Close()
		})
	}
}
