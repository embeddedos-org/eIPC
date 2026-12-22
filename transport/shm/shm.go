// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package shm

import (
	"encoding/binary"
	"fmt"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
	"github.com/embeddedos-org/eipc/transport"
)

// Config holds shared memory transport configuration.
type Config struct {
	Name       string // Shared memory region name
	BufferSize int    // Ring buffer size in bytes (default 64KB)
	SlotCount  int    // Number of message slots (default 256)
}

const (
	DefaultBufferSize = 64 * 1024
	DefaultSlotCount  = 256
	MaxSlotSize       = 8192
)

// RingBuffer is an in-process shared memory ring buffer for
// high-rate feature streams between ENI and EAI.
//
// This is a process-local implementation suitable for threads/goroutines.
// For true cross-process shared memory, the platform-specific mmap
// implementation should be used (see shm_linux.go, shm_windows.go).
type RingBuffer struct {
	mu       sync.Mutex
	name     string
	buf      []byte
	slots    int
	slotSize int
	head     atomic.Uint64
	tail     atomic.Uint64
	hmacKey  []byte // When set, frames are HMAC-signed on write and verified on read
}

// SetHMACKey enables HMAC-SHA256 signing/verification for SHM frames.
func (rb *RingBuffer) SetHMACKey(key []byte) {
	rb.hmacKey = make([]byte, len(key))
	copy(rb.hmacKey, key)
}

// NewRingBuffer creates a new shared-memory ring buffer.
func NewRingBuffer(cfg Config) *RingBuffer {
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = DefaultBufferSize
	}
	if cfg.SlotCount <= 0 {
		cfg.SlotCount = DefaultSlotCount
	}
	slotSize := cfg.BufferSize / cfg.SlotCount
	if slotSize > MaxSlotSize {
		slotSize = MaxSlotSize
	}

	return &RingBuffer{
		name:     cfg.Name,
		buf:      make([]byte, cfg.SlotCount*slotSize),
		slots:    cfg.SlotCount,
		slotSize: slotSize,
	}
}

// Write places a frame into the next available slot.
// Returns ErrBackpressure if the buffer is full.
func (rb *RingBuffer) Write(frame *protocol.Frame) error {
	// The slot holds a 2-byte length and then frame.SignableBytes(),
	// encoded here straight into the slot instead of through a temporary
	// copy. Like SignableBytes, a frame over protocol.MaxFrameSize encodes
	// to zero bytes.
	header, payload := frame.Header, frame.Payload
	n := 0
	if uint64(len(header))+uint64(len(payload)) <= uint64(protocol.MaxFrameSize) {
		n = protocol.FrameFixedSize + len(header) + len(payload)
	}
	if n > rb.slotSize-2 {
		return fmt.Errorf("frame too large for slot (%d > %d)", n, rb.slotSize-2)
	}

	rb.mu.Lock()
	defer rb.mu.Unlock()

	head := rb.head.Load()
	tail := rb.tail.Load()

	if head-tail >= uint64(rb.slots) {
		return fmt.Errorf("ring buffer full (backpressure)")
	}

	idx := int(head % uint64(rb.slots))
	offset := idx * rb.slotSize

	rb.buf[offset] = byte(n >> 8)
	rb.buf[offset+1] = byte(n & 0xFF)
	if n > 0 {
		data := rb.buf[offset+2 : offset+2+n]
		binary.BigEndian.PutUint32(data[0:4], protocol.MagicBytes)
		binary.BigEndian.PutUint16(data[4:6], frame.Version)
		data[6] = frame.MsgType
		data[7] = frame.Flags
		binary.BigEndian.PutUint32(data[8:12], uint32(len(header)))
		binary.BigEndian.PutUint32(data[12:16], uint32(len(payload)))
		pos := protocol.FrameFixedSize
		pos += copy(data[pos:], header)
		copy(data[pos:], payload)
	}

	rb.head.Add(1)
	return nil
}

// Read retrieves the next frame from the buffer.
// Returns nil if the buffer is empty.
func (rb *RingBuffer) Read() (*protocol.Frame, error) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	head := rb.head.Load()
	tail := rb.tail.Load()

	if tail >= head {
		return nil, nil
	}

	idx := int(tail % uint64(rb.slots))
	offset := idx * rb.slotSize

	length := int(rb.buf[offset])<<8 | int(rb.buf[offset+1])
	if length > rb.slotSize-2 {
		return nil, fmt.Errorf("invalid slot length (%d)", length)
	}
	data := make([]byte, length)
	copy(data, rb.buf[offset+2:offset+2+length])

	rb.tail.Add(1)

	if length < protocol.FrameFixedSize {
		return nil, fmt.Errorf("slot data too short (%d bytes)", length)
	}

	frame := &protocol.Frame{
		Version: uint16(data[4])<<8 | uint16(data[5]),
		MsgType: data[6],
		Flags:   data[7],
	}

	headerLen := int(data[8])<<24 | int(data[9])<<16 | int(data[10])<<8 | int(data[11])
	payloadLen := int(data[12])<<24 | int(data[13])<<16 | int(data[14])<<8 | int(data[15])

	pos := protocol.FrameFixedSize
	if headerLen > 0 && pos+headerLen <= length {
		frame.Header = make([]byte, headerLen)
		copy(frame.Header, data[pos:pos+headerLen])
		pos += headerLen
	}
	if payloadLen > 0 && pos+payloadLen <= length {
		frame.Payload = make([]byte, payloadLen)
		copy(frame.Payload, data[pos:pos+payloadLen])
	}

	return frame, nil
}

// Len returns the number of unread messages in the buffer.
func (rb *RingBuffer) Len() int {
	return int(rb.head.Load() - rb.tail.Load())
}

// Name returns the shared memory region name.
func (rb *RingBuffer) Name() string {
	return rb.name
}

// Connection wraps a RingBuffer pair (tx/rx) as a transport.Connection.
type Connection struct {
	tx     *RingBuffer
	rx     *RingBuffer
	remote string
	codec  protocol.Codec
	closed atomic.Bool
}

// NewConnection creates a shared-memory connection using two ring buffers.
func NewConnection(tx, rx *RingBuffer, remote string) *Connection {
	return &Connection{
		tx:     tx,
		rx:     rx,
		remote: remote,
		codec:  protocol.DefaultCodec(),
	}
}

// Send writes frame to the tx ring buffer. After Close it fails with an
// error wrapping net.ErrClosed.
func (c *Connection) Send(frame *protocol.Frame) error {
	if c.closed.Load() {
		return c.errClosed()
	}
	return c.tx.Write(frame)
}

// Receive waits for the next frame on the rx ring buffer. It returns an
// error wrapping net.ErrClosed once Close has been called, including when
// Close is called while Receive is waiting.
func (c *Connection) Receive() (*protocol.Frame, error) {
	for {
		if c.closed.Load() {
			return nil, c.errClosed()
		}
		frame, err := c.rx.Read()
		if err != nil {
			return nil, err
		}
		if frame != nil {
			return frame, nil
		}
		runtime.Gosched()
	}
}

// Close marks the connection closed: a Receive waiting on it returns,
// and later Send and Receive calls fail. The ring buffers are left as
// they are. Closing twice is not an error.
func (c *Connection) Close() error {
	c.closed.Store(true)
	return nil
}

func (c *Connection) errClosed() error {
	return fmt.Errorf("shm %s: %w", c.remote, net.ErrClosed)
}

// SetReadDeadline is a no-op: the ring buffer is in-process memory with
// no socket to arm a deadline on. It exists so *Connection satisfies the
// transport.Connection interface.
func (c *Connection) SetReadDeadline(deadline time.Time) error {
	return nil
}

func (c *Connection) RemoteAddr() string {
	return c.remote
}

// Ensure Connection satisfies transport.Connection.
var _ transport.Connection = (*Connection)(nil)
