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
func (c *ConnWrapper) Send(frame *protocol.Frame) error {
	var frameBuf []byte
	{
		// Encode frame to intermediate buffer to get length
		buf := &limitedBuffer{}
		if err := frame.Encode(buf); err != nil {
			return fmt.Errorf("encode frame: %w", err)
		}
		frameBuf = buf.Bytes()
	}

	// Write 4-byte length prefix
	lenBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(lenBuf, uint32(len(frameBuf)))
	if _, err := c.conn.Write(lenBuf); err != nil {
		return fmt.Errorf("write length: %w", err)
	}
	if _, err := c.conn.Write(frameBuf); err != nil {
		return fmt.Errorf("write frame: %w", err)
	}
	return nil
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

	frameBuf, err := readFrameBody(c.conn, frameLen)
	if err != nil {
		return nil, fmt.Errorf("read frame: %w", err)
	}

	return protocol.Decode(io.Reader(newBytesReader(frameBuf)))
}

// frameProbeSize is how much of a frame body Receive buffers before the
// peer has proven, by sending it, that the body is really coming.
const frameProbeSize = 64 << 10

// readFrameBody reads exactly frameLen bytes from r and fails the way
// io.ReadFull(r, make([]byte, frameLen)) does: io.EOF when no byte
// arrives, io.ErrUnexpectedEOF when the body is cut short, any other
// read error unchanged.
//
// The length prefix is peer-controlled, so allocating frameLen up front
// lets four bytes pin up to maxEncodedFrameSize of memory per connection
// (before authentication, too). A body larger than frameProbeSize is
// therefore read in two steps: the first frameProbeSize bytes, and only
// once they have arrived the full-size buffer for the rest.
func readFrameBody(r io.Reader, frameLen uint32) ([]byte, error) {
	if frameLen <= frameProbeSize {
		buf := make([]byte, frameLen)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		return buf, nil
	}

	probe := make([]byte, frameProbeSize)
	if _, err := io.ReadFull(r, probe); err != nil {
		return nil, err
	}
	buf := make([]byte, frameLen)
	n := copy(buf, probe)
	if _, err := io.ReadFull(r, buf[n:]); err != nil {
		// Part of the body has already been read, so running out now is
		// an unexpected EOF, as it is for a single io.ReadFull.
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return buf, nil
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
