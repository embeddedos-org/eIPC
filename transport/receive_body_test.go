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
)

// stepReader yields data in reads of at most step bytes, then returns
// err (io.EOF when err is nil).
type stepReader struct {
	data []byte
	step int
	err  error
}

func (r *stepReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		return 0, io.EOF
	}
	n := len(p)
	if n > r.step {
		n = r.step
	}
	n = copy(p[:n], r.data)
	r.data = r.data[n:]
	return n, nil
}

// readFrameBody must return what io.ReadFull into a frameLen-sized
// buffer returns: the same bytes, the same error value and text, for
// bodies that are complete, empty, cut short on either side of the
// probe boundary, or cut by a non-EOF error.
func TestReadFrameBodyMatchesReadFull(t *testing.T) {
	errBroken := errors.New("connection broken")
	lens := []uint32{0, 1, 100, frameProbeSize - 1, frameProbeSize, frameProbeSize + 1, 3 * frameProbeSize, maxEncodedFrameSize}
	for _, frameLen := range lens {
		full := make([]byte, frameLen)
		for i := range full {
			full[i] = byte(i * 7)
		}
		avail := []int{0, 1, int(frameLen) / 2, frameProbeSize - 1, frameProbeSize, frameProbeSize + 1, int(frameLen) - 1, int(frameLen)}
		for _, n := range avail {
			if n < 0 || n > int(frameLen) {
				continue
			}
			for _, tailErr := range []error{nil, errBroken} {
				for _, step := range []int{1 << 30, 4096, 7} {
					if step == 7 && frameLen > 3*frameProbeSize {
						continue // too slow at this read size
					}
					want := make([]byte, frameLen)
					_, wantErr := io.ReadFull(&stepReader{data: full[:n], step: step, err: tailErr}, want)
					got, gotErr := readFrameBody(&stepReader{data: full[:n], step: step, err: tailErr}, frameLen)

					if wantErr != gotErr {
						t.Fatalf("len=%d avail=%d step=%d tail=%v: err = %v, want %v", frameLen, n, step, tailErr, gotErr, wantErr)
					}
					if wantErr != nil {
						if got != nil {
							t.Fatalf("len=%d avail=%d: non-nil buffer on error", frameLen, n)
						}
						continue
					}
					if got == nil || !bytes.Equal(got, want) {
						t.Fatalf("len=%d avail=%d step=%d: body mismatch", frameLen, n, step)
					}
				}
			}
		}
	}
}

// Receive wraps the body error exactly as before ("read frame: ...").
func TestConnWrapperReceiveTruncatedBodyAfterProbe(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()

	go func() {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], maxEncodedFrameSize)
		_, _ = client.Write(lenBuf[:])
		_, _ = client.Write(make([]byte, frameProbeSize+10))
		client.Close()
	}()

	_, err := NewConnWrapper(server).Receive()
	if err == nil || err.Error() != "read frame: unexpected EOF" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Receive error = %v, want read frame: unexpected EOF", err)
	}
}
