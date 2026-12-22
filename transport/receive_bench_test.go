// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package transport

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"

	"github.com/embeddedos-org/eipc/protocol"
)

// fakeConn is a net.Conn whose reads come from r; other methods are not
// used by Receive.
type fakeConn struct {
	net.Conn
	r io.Reader
}

func (c *fakeConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// BenchmarkConnWrapperReceiveStalledPeer measures what Receive allocates
// when a peer sends a maximum length prefix and then only a few body
// bytes before the connection ends (a stalled or hostile peer).
func BenchmarkConnWrapperReceiveStalledPeer(b *testing.B) {
	wire := make([]byte, 4+16)
	binary.BigEndian.PutUint32(wire[:4], maxEncodedFrameSize)
	rd := bytes.NewReader(wire)
	w := NewConnWrapper(&fakeConn{r: rd})

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		rd.Reset(wire)
		if _, err := w.Receive(); !errors.Is(err, io.ErrUnexpectedEOF) {
			b.Fatalf("Receive: %v", err)
		}
	}
}

// BenchmarkConnWrapperReceiveFromReader measures Receive of complete
// frames from an in-memory connection, to show the cost of the two-step
// read on frames larger than frameProbeSize.
func BenchmarkConnWrapperReceiveFromReader(b *testing.B) {
	header := []byte(`{"service_id":"eni.min","session_id":"sess-1","request_id":"req-1","sequence":1,"timestamp":"2026-01-01T00:00:00Z","priority":0}`)
	sizes := []struct {
		name string
		size int
	}{
		{"4KB", 4 << 10},
		{"64KB", 64 << 10},
		{"1MB", int(protocol.MaxFrameSize) - len(header)},
	}
	for _, sz := range sizes {
		b.Run(sz.name, func(b *testing.B) {
			frame := &protocol.Frame{
				Version: protocol.ProtocolVersion,
				MsgType: 'i',
				Flags:   protocol.FlagHMAC,
				Header:  header,
				Payload: make([]byte, sz.size),
				MAC:     make([]byte, protocol.MACSize),
			}
			var enc bytes.Buffer
			if err := frame.Encode(&enc); err != nil {
				b.Fatalf("Encode: %v", err)
			}
			wire := make([]byte, 4+enc.Len())
			binary.BigEndian.PutUint32(wire[:4], uint32(enc.Len()))
			copy(wire[4:], enc.Bytes())
			rd := bytes.NewReader(wire)
			w := NewConnWrapper(&fakeConn{r: rd})

			b.SetBytes(int64(len(header) + sz.size))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				rd.Reset(wire)
				if _, err := w.Receive(); err != nil {
					b.Fatalf("Receive: %v", err)
				}
			}
		})
	}
}
