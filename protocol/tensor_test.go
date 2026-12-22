// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package protocol_test

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/embeddedos-org/eipc/protocol"
)

func validTensorDescriptor() *protocol.TensorDescriptor {
	return &protocol.TensorDescriptor{
		Dtype:   protocol.TensorF16,
		Shape:   []int64{1, 3, 224, 224},
		Strides: []int64{3 * 224 * 224, 224 * 224, 224, 1}, // contiguous row-major
		ShmName: "eai-infer-0",
		Offset:  4096,
		// footprint = (1 + 0*… + 2*224*224 + 223*224 + 223*1 + 223*… ) * 2
		//         = 1*3*224*224 elements * 2 bytes = 301056
		Size:         301056,
		Capabilities: []string{"inference.local", "tensor.read"},
		ModelDigest:  "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	}
}

func TestTensorDescriptorRoundTrip(t *testing.T) {
	original := validTensorDescriptor()

	var buf bytes.Buffer
	if err := original.Encode(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}

	decoded, err := protocol.DecodeTensor(&buf)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if !reflect.DeepEqual(original, decoded) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", decoded, original)
	}

	if err := decoded.Validate(); err != nil {
		t.Fatalf("validate decoded: %v", err)
	}
}

func TestTensorDescriptorDtypeMirrorsEAI(t *testing.T) {
	// Numeric values must stay aligned with eAI's eai_dtype_t
	// (eAI accel/include/eai/accel.h).
	want := map[protocol.TensorDtype]uint8{
		protocol.TensorF32:  0,
		protocol.TensorF16:  1,
		protocol.TensorBF16: 2,
		protocol.TensorINT8: 3,
		protocol.TensorINT4: 4,
		protocol.TensorQ4_0: 5,
		protocol.TensorQ8_0: 7,
	}
	for dt, v := range want {
		if uint8(dt) != v {
			t.Errorf("dtype %d: got value %d, want %d (eai_dtype_t drift)", dt, uint8(dt), v)
		}
	}
}

func TestTensorDescriptorValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*protocol.TensorDescriptor)
		wantErr bool
	}{
		{"valid", func(d *protocol.TensorDescriptor) {}, false},
		{"zero dim", func(d *protocol.TensorDescriptor) { d.Shape[1] = 0 }, true},
		{"negative dim", func(d *protocol.TensorDescriptor) { d.Shape[0] = -2 }, true},
		{"no dims", func(d *protocol.TensorDescriptor) { d.Shape, d.Strides = nil, nil }, true},
		{"strides/shape length mismatch", func(d *protocol.TensorDescriptor) { d.Strides = d.Strides[:2] }, true},
		{"negative stride", func(d *protocol.TensorDescriptor) { d.Strides[3] = -1 }, true},
		{"size smaller than footprint", func(d *protocol.TensorDescriptor) { d.Size = 1024 }, true},
		{"empty shm name with nonzero size", func(d *protocol.TensorDescriptor) { d.ShmName = "" }, true},
		{"unknown dtype", func(d *protocol.TensorDescriptor) { d.Dtype = protocol.TensorDtype(42) }, true},
		{"eai-only Q4_1 not transported", func(d *protocol.TensorDescriptor) { d.Dtype = protocol.TensorDtype(6) }, true},
		{"bad model digest", func(d *protocol.TensorDescriptor) { d.ModelDigest = "not-a-digest" }, true},
		{"empty digest ok", func(d *protocol.TensorDescriptor) { d.ModelDigest = "" }, false},
		{"empty capabilities ok", func(d *protocol.TensorDescriptor) { d.Capabilities = nil }, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := validTensorDescriptor()
			tc.mutate(d)
			err := d.Validate()
			if tc.wantErr && err == nil {
				t.Errorf("Validate() = nil, want error")
			}
			if !tc.wantErr && err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}
}

func TestTensorDescriptorDecodeHostile(t *testing.T) {
	// Truncated stream.
	var buf bytes.Buffer
	if err := validTensorDescriptor().Encode(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}
	if _, err := protocol.DecodeTensor(bytes.NewReader(buf.Bytes()[:7])); err == nil {
		t.Errorf("DecodeTensor(truncated) = nil, want error")
	}

	// Bogus ndim must not allocate.
	if _, err := protocol.DecodeTensor(bytes.NewReader([]byte{0, 255})); err == nil {
		t.Errorf("DecodeTensor(ndim=255) = nil, want error")
	}

	// Garbage entirely.
	if _, err := protocol.DecodeTensor(strings.NewReader("")); err == nil {
		t.Errorf("DecodeTensor(empty) = nil, want error")
	}
}

func TestTensorDescriptorValidateAfterDecode(t *testing.T) {
	// A descriptor that decodes but is semantically inconsistent must fail
	// Validate before anything is mapped.
	d := validTensorDescriptor()
	d.Size = 16 // smaller than footprint

	var buf bytes.Buffer
	if err := d.Encode(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}
	decoded, err := protocol.DecodeTensor(&buf)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if err := decoded.Validate(); err == nil {
		t.Errorf("Validate() = nil for undersized span, want error")
	}
}

// Every truncation of a valid encoding fails with the error of the
// field being read, wrapping io.EOF when the field got no bytes and
// io.ErrUnexpectedEOF when it got some.
func TestTensorDecodeTruncationErrors(t *testing.T) {
	var buf bytes.Buffer
	if err := validTensorDescriptor().Encode(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}
	enc := buf.Bytes()
	if len(enc) != 193 {
		t.Fatalf("encoding is %d bytes, want 193 (table below assumes it)", len(enc))
	}
	ranges := []struct {
		from, to int // prefix lengths [from, to)
		msg      string
	}{
		{0, 1, "read dtype/ndim: EOF"},
		{1, 2, "read dtype/ndim: unexpected EOF"},
		{2, 3, "read shape: EOF"},
		{3, 34, "read shape: unexpected EOF"},
		{34, 35, "read strides: EOF"},
		{35, 66, "read strides: unexpected EOF"},
		{66, 67, "read shm_name length: EOF"},
		{67, 68, "read shm_name length: unexpected EOF"},
		{68, 69, "read shm_name: EOF"},
		{69, 79, "read shm_name: unexpected EOF"},
		{79, 80, "read offset/size: EOF"},
		{80, 95, "read offset/size: unexpected EOF"},
		{95, 96, "read capability count: EOF"},
		{96, 97, "read capability count: unexpected EOF"},
		{97, 98, "read capability length: EOF"},
		{98, 99, "read capability length: unexpected EOF"},
		{99, 100, "read capability: EOF"},
		{100, 114, "read capability: unexpected EOF"},
		{114, 115, "read capability length: EOF"},
		{115, 116, "read capability length: unexpected EOF"},
		{116, 117, "read capability: EOF"},
		{117, 127, "read capability: unexpected EOF"},
		{127, 128, "read model_digest length: EOF"},
		{128, 129, "read model_digest length: unexpected EOF"},
		{129, 130, "read model_digest: EOF"},
		{130, 193, "read model_digest: unexpected EOF"},
	}
	for _, rg := range ranges {
		want := io.EOF
		if strings.HasSuffix(rg.msg, "unexpected EOF") {
			want = io.ErrUnexpectedEOF
		}
		for n := rg.from; n < rg.to; n++ {
			d, err := protocol.DecodeTensor(bytes.NewReader(enc[:n]))
			if d != nil || err == nil || err.Error() != rg.msg || !errors.Is(err, want) {
				t.Fatalf("DecodeTensor(prefix %d) = (%v, %v), want (nil, %q wrapping %v)", n, d, err, rg.msg, want)
			}
		}
	}
}

// Out-of-bounds counts and lengths are refused with ErrTensorTooLarge
// before the field they size is read.
func TestTensorDecodeBoundErrors(t *testing.T) {
	be16 := func(v int) []byte { return []byte{byte(v >> 8), byte(v)} }
	dims := make([]byte, 16) // ndim=1: shape + strides
	off := make([]byte, 16)
	cases := []struct {
		name string
		in   []byte
		msg  string
	}{
		{"ndim 0", []byte{0, 0}, "eipc: tensor descriptor exceeds decode bounds: ndim=0"},
		{"ndim 9", []byte{0, 9}, "eipc: tensor descriptor exceeds decode bounds: ndim=9"},
		{"shm_name too long", concat([]byte{0, 1}, dims, be16(257)),
			"eipc: tensor descriptor exceeds decode bounds: shm_name length 257"},
		{"too many caps", concat([]byte{0, 1}, dims, be16(0), off, be16(33)),
			"eipc: tensor descriptor exceeds decode bounds: 33 capabilities"},
		{"cap too long", concat([]byte{0, 1}, dims, be16(0), off, be16(1), be16(129)),
			"eipc: tensor descriptor exceeds decode bounds: capability length 129"},
		{"digest too long", concat([]byte{0, 1}, dims, be16(0), off, be16(0), be16(129)),
			"eipc: tensor descriptor exceeds decode bounds: model_digest length 129"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := protocol.DecodeTensor(bytes.NewReader(tc.in))
			if d != nil || err == nil || err.Error() != tc.msg || !errors.Is(err, protocol.ErrTensorTooLarge) {
				t.Fatalf("DecodeTensor = (%v, %v), want (nil, %q)", d, err, tc.msg)
			}
		})
	}
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// Appending to a decoded Shape must not overwrite Strides.
func TestTensorDecodeShapeStridesIndependent(t *testing.T) {
	var buf bytes.Buffer
	if err := validTensorDescriptor().Encode(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}
	d, err := protocol.DecodeTensor(&buf)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(d.Shape) != cap(d.Shape) || len(d.Strides) != cap(d.Strides) {
		t.Fatalf("cap(Shape)=%d cap(Strides)=%d, want len %d", cap(d.Shape), cap(d.Strides), len(d.Shape))
	}
	want := append([]int64(nil), d.Strides...)
	_ = append(d.Shape, 99)
	if !reflect.DeepEqual(d.Strides, want) {
		t.Fatalf("Strides changed after append to Shape: %v, want %v", d.Strides, want)
	}
}

func BenchmarkTensorDecode(b *testing.B) {
	var buf bytes.Buffer
	if err := validTensorDescriptor().Encode(&buf); err != nil {
		b.Fatalf("encode: %v", err)
	}
	enc := buf.Bytes()
	r := bytes.NewReader(enc)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Reset(enc)
		if _, err := protocol.DecodeTensor(r); err != nil {
			b.Fatal(err)
		}
	}
}
