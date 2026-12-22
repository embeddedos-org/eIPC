// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Magic bytes: "EIPC" = 0x45495043
const (
	MagicBytes      uint32 = 0x45495043
	MaxFrameSize    uint32 = 1 << 20 // 1 MB
	MACSize                = 32      // HMAC-SHA256
	ProtocolVersion uint16 = 1
)

var (
	ErrBadMagic      = errors.New("eipc: invalid magic bytes")
	ErrBadVersion    = errors.New("eipc: unsupported protocol version")
	ErrFrameTooLarge = errors.New("eipc: frame exceeds maximum size")
)

// Frame flags
const (
	FlagHMAC      uint8 = 1 << 0 // Frame carries an HMAC
	FlagCompress  uint8 = 1 << 1 // Payload is compressed (future)
	FlagEncrypted uint8 = 1 << 2 // Payload is encrypted with AES-GCM
)

// Frame is the on-the-wire representation of an EIPC message.
//
// Wire format:
//
//	[magic:4][version:2][msg_type:1][flags:1][header_len:4][payload_len:4][header][payload][mac:32?]
type Frame struct {
	Version uint16
	MsgType uint8
	Flags   uint8
	Header  []byte
	Payload []byte
	MAC     []byte // Present only when FlagHMAC is set
}

// FrameFixedSize is the byte count of the fixed-width preamble.
const FrameFixedSize = 4 + 2 + 1 + 1 + 4 + 4 // 16 bytes

// Encode writes the frame to w in the EIPC wire format.
func (f *Frame) Encode(w io.Writer) error {
	if uint64(len(f.Header))+uint64(len(f.Payload)) > uint64(MaxFrameSize) {
		return ErrFrameTooLarge
	}

	buf := make([]byte, FrameFixedSize)
	binary.BigEndian.PutUint32(buf[0:4], MagicBytes)
	binary.BigEndian.PutUint16(buf[4:6], f.Version)
	buf[6] = f.MsgType
	buf[7] = f.Flags
	binary.BigEndian.PutUint32(buf[8:12], uint32(len(f.Header)))
	binary.BigEndian.PutUint32(buf[12:16], uint32(len(f.Payload)))

	if _, err := w.Write(buf); err != nil {
		return fmt.Errorf("write preamble: %w", err)
	}
	if _, err := w.Write(f.Header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}
	if _, err := w.Write(f.Payload); err != nil {
		return fmt.Errorf("write payload: %w", err)
	}
	if f.Flags&FlagHMAC != 0 && len(f.MAC) == MACSize {
		if _, err := w.Write(f.MAC); err != nil {
			return fmt.Errorf("write mac: %w", err)
		}
	}
	return nil
}

// Decode reads a frame from r in the EIPC wire format.
func Decode(r io.Reader) (*Frame, error) {
	preamble := make([]byte, FrameFixedSize)
	if _, err := io.ReadFull(r, preamble); err != nil {
		return nil, fmt.Errorf("read preamble: %w", err)
	}

	magic := binary.BigEndian.Uint32(preamble[0:4])
	if magic != MagicBytes {
		return nil, ErrBadMagic
	}

	version := binary.BigEndian.Uint16(preamble[4:6])
	if version != ProtocolVersion {
		return nil, ErrBadVersion
	}

	f := &Frame{
		Version: version,
		MsgType: preamble[6],
		Flags:   preamble[7],
	}

	headerLen := binary.BigEndian.Uint32(preamble[8:12])
	payloadLen := binary.BigEndian.Uint32(preamble[12:16])

	if uint64(headerLen)+uint64(payloadLen) > uint64(MaxFrameSize) {
		return nil, ErrFrameTooLarge
	}

	if headerLen > 0 {
		f.Header = make([]byte, headerLen)
		if _, err := io.ReadFull(r, f.Header); err != nil {
			return nil, fmt.Errorf("read header: %w", err)
		}
	}

	if payloadLen > 0 {
		f.Payload = make([]byte, payloadLen)
		if _, err := io.ReadFull(r, f.Payload); err != nil {
			return nil, fmt.Errorf("read payload: %w", err)
		}
	}

	if f.Flags&FlagHMAC != 0 {
		f.MAC = make([]byte, MACSize)
		if _, err := io.ReadFull(r, f.MAC); err != nil {
			return nil, fmt.Errorf("read mac: %w", err)
		}
	}

	return f, nil
}

// DecodeBytes decodes a frame from buf, which holds the frame's wire
// bytes. It makes the same checks in the same order as Decode and
// returns the same errors (Decode on a reader over buf), but the Header,
// Payload and MAC of the returned frame are subslices of buf instead of
// copies. Each has cap == len, so appending to one cannot overwrite
// another. The caller must not modify buf while the frame is in use.
// Bytes after the frame are ignored, as with Decode. See
// ExampleDecodeBytes.
func DecodeBytes(buf []byte) (*Frame, error) {
	preamble, rest, err := takeFull(buf, FrameFixedSize)
	if err != nil {
		return nil, fmt.Errorf("read preamble: %w", err)
	}

	magic := binary.BigEndian.Uint32(preamble[0:4])
	if magic != MagicBytes {
		return nil, ErrBadMagic
	}

	version := binary.BigEndian.Uint16(preamble[4:6])
	if version != ProtocolVersion {
		return nil, ErrBadVersion
	}

	f := &Frame{
		Version: version,
		MsgType: preamble[6],
		Flags:   preamble[7],
	}

	headerLen := binary.BigEndian.Uint32(preamble[8:12])
	payloadLen := binary.BigEndian.Uint32(preamble[12:16])

	if uint64(headerLen)+uint64(payloadLen) > uint64(MaxFrameSize) {
		return nil, ErrFrameTooLarge
	}

	if headerLen > 0 {
		if f.Header, rest, err = takeFull(rest, int(headerLen)); err != nil {
			return nil, fmt.Errorf("read header: %w", err)
		}
	}

	if payloadLen > 0 {
		if f.Payload, rest, err = takeFull(rest, int(payloadLen)); err != nil {
			return nil, fmt.Errorf("read payload: %w", err)
		}
	}

	if f.Flags&FlagHMAC != 0 {
		if f.MAC, _, err = takeFull(rest, MACSize); err != nil {
			return nil, fmt.Errorf("read mac: %w", err)
		}
	}

	return f, nil
}

// takeFull splits the first n (> 0) bytes off buf, failing the way
// io.ReadFull does on a reader over buf: io.EOF when buf is empty and
// io.ErrUnexpectedEOF when it holds fewer than n bytes.
func takeFull(buf []byte, n int) (field, rest []byte, err error) {
	if len(buf) == 0 {
		return nil, buf, io.EOF
	}
	if len(buf) < n {
		return nil, buf, io.ErrUnexpectedEOF
	}
	return buf[:n:n], buf[n:], nil
}

// SignableBytes returns the portion of the frame that is covered by the MAC
// (everything except the MAC itself).
func (f *Frame) SignableBytes() []byte {
	if uint64(len(f.Header))+uint64(len(f.Payload)) > uint64(MaxFrameSize) {
		return nil
	}
	size := FrameFixedSize + len(f.Header) + len(f.Payload)
	buf := make([]byte, 0, size)

	preamble := make([]byte, FrameFixedSize)
	binary.BigEndian.PutUint32(preamble[0:4], MagicBytes)
	binary.BigEndian.PutUint16(preamble[4:6], f.Version)
	preamble[6] = f.MsgType
	preamble[7] = f.Flags
	binary.BigEndian.PutUint32(preamble[8:12], uint32(len(f.Header)))
	binary.BigEndian.PutUint32(preamble[12:16], uint32(len(f.Payload)))

	buf = append(buf, preamble...)
	buf = append(buf, f.Header...)
	buf = append(buf, f.Payload...)
	return buf
}
