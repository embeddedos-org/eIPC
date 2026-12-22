// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package shm

import (
	"bytes"
	"encoding/binary"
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

// putSlot writes raw slot contents (length prefix plus data) into slot idx
// and advances head, bypassing Write so malformed slots can be built.
func putSlot(rb *RingBuffer, idx int, length int, data []byte) {
	off := idx * rb.slotSize
	rb.buf[off] = byte(length >> 8)
	rb.buf[off+1] = byte(length & 0xFF)
	copy(rb.buf[off+2:off+rb.slotSize], data)
	rb.head.Add(1)
}

func preamble(version uint16, msgType, flags byte, headerLen, payloadLen uint32) []byte {
	p := make([]byte, protocol.FrameFixedSize)
	binary.BigEndian.PutUint32(p[0:4], protocol.MagicBytes)
	binary.BigEndian.PutUint16(p[4:6], version)
	p[6] = msgType
	p[7] = flags
	binary.BigEndian.PutUint32(p[8:12], headerLen)
	binary.BigEndian.PutUint32(p[12:16], payloadLen)
	return p
}

// TestRingBufferReadFields pins the frame Read builds from a slot,
// including that it owns its Header and Payload (no aliasing of the ring).
func TestRingBufferReadFields(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "fields", BufferSize: 1024, SlotCount: 4})
	in := &protocol.Frame{Version: 0x0102, MsgType: 'i', Flags: protocol.FlagHMAC, Header: []byte(`{"a":1}`), Payload: []byte("payload")}
	if err := rb.Write(in); err != nil {
		t.Fatal(err)
	}
	got, err := rb.Read()
	if err != nil || got == nil {
		t.Fatalf("Read: %v, %v", got, err)
	}
	if got.Version != in.Version || got.MsgType != in.MsgType || got.Flags != in.Flags {
		t.Fatalf("fixed fields: got %d/%c/%d", got.Version, got.MsgType, got.Flags)
	}
	if !bytes.Equal(got.Header, in.Header) || !bytes.Equal(got.Payload, in.Payload) || got.MAC != nil {
		t.Fatalf("got header %q payload %q mac %v", got.Header, got.Payload, got.MAC)
	}
	if cap(got.Header) != len(got.Header) || cap(got.Payload) != len(got.Payload) {
		t.Fatalf("cap header %d payload %d, want exact", cap(got.Header), cap(got.Payload))
	}
	for i := range rb.buf {
		rb.buf[i] = 0xEE
	}
	if !bytes.Equal(got.Header, in.Header) || !bytes.Equal(got.Payload, in.Payload) {
		t.Fatal("returned frame aliases the ring buffer")
	}

	// Empty header and payload stay nil.
	if err := rb.Write(&protocol.Frame{Version: 1, MsgType: 'h'}); err != nil {
		t.Fatal(err)
	}
	got, err = rb.Read()
	if err != nil || got == nil || got.Header != nil || got.Payload != nil {
		t.Fatalf("empty frame: got %+v, %v", got, err)
	}
}

// TestRingBufferReadMalformedSlots pins how Read treats slots it did not
// write itself: the error text, whether the slot is consumed, and the
// silent drop of header or payload whose declared length overruns the slot.
func TestRingBufferReadMalformedSlots(t *testing.T) {
	rb := NewRingBuffer(Config{Name: "bad", BufferSize: 512, SlotCount: 8})

	// Length beyond the slot: error, slot not consumed.
	putSlot(rb, 0, rb.slotSize-1, nil)
	for i := 0; i < 2; i++ {
		f, err := rb.Read()
		if f != nil || err == nil || err.Error() != "invalid slot length (63)" {
			t.Fatalf("invalid length read %d: got %v, %v", i, f, err)
		}
		if rb.Len() != 1 {
			t.Fatalf("invalid length consumed the slot: Len()=%d", rb.Len())
		}
	}

	rb = NewRingBuffer(Config{Name: "bad", BufferSize: 512, SlotCount: 8})
	// Shorter than the preamble: error, slot consumed.
	putSlot(rb, 0, protocol.FrameFixedSize-1, nil)
	f, err := rb.Read()
	if f != nil || err == nil || err.Error() != "slot data too short (15 bytes)" {
		t.Fatalf("short slot: got %v, %v", f, err)
	}
	if rb.Len() != 0 {
		t.Fatalf("short slot not consumed: Len()=%d", rb.Len())
	}

	// Header length overruns the slot: header dropped and payload read
	// from where the header would have started.
	data := append(preamble(1, 'i', 0, 100, 3), 'a', 'b', 'c')
	putSlot(rb, 1, len(data), data)
	f, err = rb.Read()
	if err != nil || f == nil || f.Header != nil || string(f.Payload) != "abc" {
		t.Fatalf("overrun header: got %+v, %v", f, err)
	}

	// Payload length overruns the slot: payload dropped, header kept.
	data = append(preamble(1, 'i', 0, 2, 50), 'h', 'h', 'p')
	putSlot(rb, 2, len(data), data)
	f, err = rb.Read()
	if err != nil || f == nil || string(f.Header) != "hh" || f.Payload != nil {
		t.Fatalf("overrun payload: got %+v, %v", f, err)
	}

	// Magic is not checked; version and flags are copied as-is.
	data = preamble(7, 'z', 0xFF, 0, 0)
	data[0] = 0
	putSlot(rb, 3, len(data), data)
	f, err = rb.Read()
	if err != nil || f == nil || f.Version != 7 || f.MsgType != 'z' || f.Flags != 0xFF {
		t.Fatalf("bad magic: got %+v, %v", f, err)
	}
}
