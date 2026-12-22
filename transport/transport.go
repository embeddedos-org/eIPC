// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package transport

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
)

// Transport is the pluggable transport abstraction for EIPC.
type Transport interface {
	// Listen starts accepting connections on the transport.
	Listen(address string) error
	// Dial connects to a remote transport endpoint.
	Dial(address string) (Connection, error)
	// Accept waits for and returns the next inbound connection.
	Accept() (Connection, error)
	// Close shuts down the transport listener.
	Close() error
}

// Connection represents a single bidirectional EIPC link.
type Connection interface {
	// Send encodes and transmits a frame.
	Send(frame *protocol.Frame) error
	// Receive reads and decodes the next frame.
	Receive() (*protocol.Frame, error)
	// RemoteAddr returns the remote address of the connection.
	RemoteAddr() string
	// SetReadDeadline sets an absolute deadline for the next Receive;
	// a receive running past it fails with a timeout error. A zero time
	// clears the deadline. Transports without a socket (in-process
	// shared memory) accept the call and ignore it.
	SetReadDeadline(deadline time.Time) error
	// Close shuts down the connection.
	Close() error
}

// maxEncodedFrameSize is the largest frame Frame.Encode can produce:
// protocol.MaxFrameSize bounds the header and payload together, and the
// encoded frame adds the fixed preamble and, when FlagHMAC is set, the MAC.
const maxEncodedFrameSize = uint32(protocol.FrameFixedSize) + protocol.MaxFrameSize + uint32(protocol.MACSize)

// ConnWrapper wraps a net.Conn with length-prefixed frame I/O.
type ConnWrapper struct {
	conn net.Conn
}

// NewConnWrapper wraps an existing net.Conn for EIPC frame transport.
func NewConnWrapper(conn net.Conn) *ConnWrapper {
	return &ConnWrapper{conn: conn}
}

// Send writes a length-prefixed frame to the connection.
//
// The 4-byte length prefix and the encoded frame go out in one Write
// from one buffer sized up front. A failure before the whole prefix is
// written is reported as "write length", any later failure as "write
// frame".
func (c *ConnWrapper) Send(frame *protocol.Frame) error {
	// Encode after a 4-byte gap for the length prefix.
	buf := &limitedBuffer{data: make([]byte, 4, 4+encodedSize(frame))}
	if err := frame.Encode(buf); err != nil {
		return fmt.Errorf("encode frame: %w", err)
	}
	wire := buf.Bytes()
	binary.BigEndian.PutUint32(wire[:4], uint32(len(wire)-4))

	if n, err := c.conn.Write(wire); err != nil {
		if n < 4 {
			return fmt.Errorf("write length: %w", err)
		}
		return fmt.Errorf("write frame: %w", err)
	}
	return nil
}

// encodedSize returns the number of bytes Frame.Encode writes for f, or
// 0 when Encode will reject f as too large so nothing is allocated for
// it. It only sizes a buffer; the bytes come from Encode itself.
func encodedSize(f *protocol.Frame) int {
	if uint64(len(f.Header))+uint64(len(f.Payload)) > uint64(protocol.MaxFrameSize) {
		return 0
	}
	n := protocol.FrameFixedSize + len(f.Header) + len(f.Payload)
	if f.Flags&protocol.FlagHMAC != 0 && len(f.MAC) == protocol.MACSize {
		n += protocol.MACSize
	}
	return n
}

// Receive reads a length-prefixed frame from the connection.
func (c *ConnWrapper) Receive() (*protocol.Frame, error) {
	lenBuf := make([]byte, 4)
	if _, err := io.ReadFull(c.conn, lenBuf); err != nil {
		return nil, fmt.Errorf("read length: %w", err)
	}
	frameLen := binary.BigEndian.Uint32(lenBuf)
	if frameLen > maxEncodedFrameSize {
		return nil, fmt.Errorf("frame too large: %d bytes", frameLen)
	}

	frameBuf := make([]byte, frameLen)
	if _, err := io.ReadFull(c.conn, frameBuf); err != nil {
		return nil, fmt.Errorf("read frame: %w", err)
	}

	return protocol.Decode(io.Reader(newBytesReader(frameBuf)))
}

// RemoteAddr returns the remote address string.
func (c *ConnWrapper) RemoteAddr() string {
	return c.conn.RemoteAddr().String()
}

// SetReadDeadline sets the read deadline on the underlying connection.
// A receive that runs past the deadline fails, so an idle or stalled
// peer cannot hold a server connection slot forever.
func (c *ConnWrapper) SetReadDeadline(deadline time.Time) error {
	return c.conn.SetReadDeadline(deadline)
}

// Close closes the underlying connection.
func (c *ConnWrapper) Close() error {
	return c.conn.Close()
}

// limitedBuffer is a simple bytes.Buffer replacement to avoid import cycle issues.
type limitedBuffer struct {
	data []byte
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte {
	return b.data
}

// bytesReader wraps a byte slice as an io.Reader.
type bytesReader struct {
	data []byte
	pos  int
}

func newBytesReader(data []byte) *bytesReader {
	return &bytesReader{data: data}
}

func (r *bytesReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
