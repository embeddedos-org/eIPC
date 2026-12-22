// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package shm

import (
	"bytes"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
)

func TestRingBufferWriteRead(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "test", BufferSize: 8192, SlotCount: 8})

	frame := &protocol.Frame{
		Version: 1,
		MsgType: 'i',
		Flags:   0,
		Header:  []byte(`{"service_id":"test"}`),
		Payload: []byte(`{"intent":"move_left"}`),
	}

	if err := rb.Write(frame); err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	if rb.Len() != 1 {
		t.Errorf("expected Len()=1, got %d", rb.Len())
	}

	readFrame, err := rb.Read()
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if readFrame == nil {
		t.Fatal("Read returned nil frame")
	}
	if readFrame.MsgType != 'i' {
		t.Errorf("expected msg_type 'i', got %c", readFrame.MsgType)
	}
}

func TestRingBufferEmpty(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "empty", BufferSize: 4096, SlotCount: 4})

	frame, err := rb.Read()
	if err != nil {
		t.Fatalf("Read from empty buffer should not error: %v", err)
	}
	if frame != nil {
		t.Error("Read from empty buffer should return nil")
	}
}

func TestRingBufferFull(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "full", BufferSize: 4096, SlotCount: 2})

	frame := &protocol.Frame{
		Version: 1,
		MsgType: 'h',
		Header:  []byte(`{}`),
		Payload: []byte(`{}`),
	}

	_ = rb.Write(frame)
	_ = rb.Write(frame)

	err := rb.Write(frame)
	if err == nil {
		t.Error("expected backpressure error when buffer is full")
	}
}

func TestConnectionInterface(t *testing.T) {
	txBuf := NewRingBuffer(Config{Name: "tx", BufferSize: 8192, SlotCount: 8})
	rxBuf := NewRingBuffer(Config{Name: "rx", BufferSize: 8192, SlotCount: 8})

	conn := NewConnection(txBuf, rxBuf, "shm://test")

	if conn.RemoteAddr() != "shm://test" {
		t.Errorf("expected remote addr shm://test, got %s", conn.RemoteAddr())
	}

	if err := conn.Close(); err != nil {
		t.Errorf("Close should not error: %v", err)
	}
}

func TestRingBufferName(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "my-region"})
	if rb.Name() != "my-region" {
		t.Errorf("expected name my-region, got %s", rb.Name())
	}
}

func TestConnectionCloseUnblocksReceive(t *testing.T) {
	txBuf := NewRingBuffer(Config{Name: "tx", BufferSize: 8192, SlotCount: 8})
	rxBuf := NewRingBuffer(Config{Name: "rx", BufferSize: 8192, SlotCount: 8})
	conn := NewConnection(txBuf, rxBuf, "shm://test")

	// Nothing is ever written to rx, so Receive waits until Close.
	done := make(chan error, 1)
	go func() {
		_, err := conn.Receive()
		done <- err
	}()

	time.Sleep(20 * time.Millisecond)
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Receive after Close: got %v, want net.ErrClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Receive still blocked 2s after Close")
	}

	if _, err := conn.Receive(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("Receive on a closed connection: got %v, want net.ErrClosed", err)
	}
	frame := &protocol.Frame{Version: 1, MsgType: 'h', Header: []byte(`{}`), Payload: []byte(`{}`)}
	if err := conn.Send(frame); !errors.Is(err, net.ErrClosed) {
		t.Errorf("Send on a closed connection: got %v, want net.ErrClosed", err)
	}
	if txBuf.Len() != 0 {
		t.Errorf("Send on a closed connection wrote %d frame(s)", txBuf.Len())
	}
}

func BenchmarkRingBufferWriteRead(b *testing.B) {
	cases := []struct {
		name    string
		cfg     Config
		payload int
	}{
		// Default config: 256 slots of 256 bytes.
		{"128B", Config{Name: "bench"}, 128},
		// Largest slot size (MaxSlotSize).
		{"4KB", Config{Name: "bench", BufferSize: 1 << 20, SlotCount: 128}, 4096},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			rb := NewRingBuffer(c.cfg)
			frame := &protocol.Frame{
				Version: protocol.ProtocolVersion,
				MsgType: 'i',
				Header:  []byte(`{"service_id":"eni.min","seq":1}`),
				Payload: make([]byte, c.payload),
			}
			b.SetBytes(int64(c.payload))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := rb.Write(frame); err != nil {
					b.Fatal(err)
				}
				f, err := rb.Read()
				if err != nil || f == nil {
					b.Fatalf("Read: %v, %v", f, err)
				}
			}
		})
	}
}

// TestRingBufferWriteSlotLayout pins the slot bytes Write produces:
// a 2-byte big-endian length, then exactly frame.SignableBytes(), with the
// rest of the slot left untouched.
func TestRingBufferWriteSlotLayout(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "layout", BufferSize: 1024, SlotCount: 4})
	for i := range rb.buf {
		rb.buf[i] = 0xEE
	}
	frames := []*protocol.Frame{
		{Version: 1, MsgType: 'i', Flags: protocol.FlagHMAC, Header: []byte(`{"a":1}`), Payload: []byte("payload")},
		{Version: 0x0102, MsgType: 'h'},
		{Version: 1, MsgType: 'x', Payload: []byte{0, 1, 2}},
	}
	for i, f := range frames {
		if err := rb.Write(f); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
		want := f.SignableBytes()
		slot := rb.buf[i*rb.slotSize : (i+1)*rb.slotSize]
		if n := int(slot[0])<<8 | int(slot[1]); n != len(want) {
			t.Fatalf("frame %d: slot length %d, want %d", i, n, len(want))
		}
		if !bytes.Equal(slot[2:2+len(want)], want) {
			t.Fatalf("frame %d: slot bytes %x, want %x", i, slot[2:2+len(want)], want)
		}
		for j, c := range slot[2+len(want):] {
			if c != 0xEE {
				t.Fatalf("frame %d: byte %d past the frame changed to %#x", i, 2+len(want)+j, c)
			}
		}
	}
}

func TestRingBufferWriteErrors(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "errs", BufferSize: 128, SlotCount: 2})
	big := &protocol.Frame{Version: 1, MsgType: 'i', Payload: make([]byte, 60)}
	err := rb.Write(big)
	if err == nil || err.Error() != "frame too large for slot (76 > 62)" {
		t.Fatalf("oversized frame: got %v", err)
	}
	if rb.Len() != 0 {
		t.Fatalf("oversized frame advanced head: Len()=%d", rb.Len())
	}

	small := &protocol.Frame{Version: 1, MsgType: 'h'}
	_ = rb.Write(small)
	_ = rb.Write(small)
	err = rb.Write(small)
	if err == nil || err.Error() != "ring buffer full (backpressure)" {
		t.Fatalf("full buffer: got %v", err)
	}
	// The size check comes before the full check.
	err = rb.Write(big)
	if err == nil || err.Error() != "frame too large for slot (76 > 62)" {
		t.Fatalf("oversized frame on full buffer: got %v", err)
	}
}

// TestRingBufferWriteOverMaxFrameSize pins existing behavior: a frame over
// protocol.MaxFrameSize has no signable bytes, so Write stores a zero-length
// slot and the next Read reports it as too short.
func TestRingBufferWriteOverMaxFrameSize(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "max", BufferSize: 1024, SlotCount: 4})
	f := &protocol.Frame{Version: 1, MsgType: 'i', Payload: make([]byte, protocol.MaxFrameSize+1)}
	if err := rb.Write(f); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if rb.Len() != 1 {
		t.Fatalf("Len()=%d, want 1", rb.Len())
	}
	if rb.buf[0] != 0 || rb.buf[1] != 0 {
		t.Fatalf("slot length %d, want 0", int(rb.buf[0])<<8|int(rb.buf[1]))
	}
	got, err := rb.Read()
	if got != nil || err == nil || err.Error() != "slot data too short (0 bytes)" {
		t.Fatalf("Read: got %v, %v", got, err)
	}
}
