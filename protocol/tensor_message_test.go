// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package protocol_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/embeddedos-org/eipc/protocol"
)

func TestTensorMessagePayloadRoundTrip(t *testing.T) {
	original := validTensorDescriptor()

	payload, capability, err := original.MessagePayload()
	if err != nil {
		t.Fatalf("MessagePayload: %v", err)
	}
	if capability != original.Capabilities[0] {
		t.Fatalf("primary capability = %q, want first claim %q", capability, original.Capabilities[0])
	}

	decoded, err := protocol.TensorFromPayload(payload, capability)
	if err != nil {
		t.Fatalf("TensorFromPayload: %v", err)
	}
	if !reflect.DeepEqual(original, decoded) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", decoded, original)
	}
}

func TestTensorMessagePayloadRefusesNoCapabilities(t *testing.T) {
	d := validTensorDescriptor()
	d.Capabilities = nil

	if _, _, err := d.MessagePayload(); !errors.Is(err, protocol.ErrTensorNoCapability) {
		t.Fatalf("MessagePayload with no claims: err = %v, want ErrTensorNoCapability", err)
	}
}

func TestTensorFromPayloadRejectsCapabilityMismatch(t *testing.T) {
	d := validTensorDescriptor()
	payload, _, err := d.MessagePayload()
	if err != nil {
		t.Fatalf("MessagePayload: %v", err)
	}

	for _, bogus := range []string{"inference.admin", "tensor.write", ""} {
		if _, err := protocol.TensorFromPayload(payload, bogus); !errors.Is(err, protocol.ErrTensorCapabilityMismatch) {
			t.Errorf("capability %q: err = %v, want ErrTensorCapabilityMismatch", bogus, err)
		}
	}

	// Any declared claim — not only the primary — is a valid assertion.
	if _, err := protocol.TensorFromPayload(payload, d.Capabilities[1]); err != nil {
		t.Errorf("secondary claim should extract: %v", err)
	}
}

// MessagePayload returns exactly Encode's bytes, in a slice the
// caller owns: two calls never share storage.
func TestTensorMessagePayloadMatchesEncode(t *testing.T) {
	d := validTensorDescriptor()
	var want bytes.Buffer
	if err := d.Encode(&want); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	p1, _, err := d.MessagePayload()
	if err != nil {
		t.Fatalf("MessagePayload: %v", err)
	}
	if !bytes.Equal(p1, want.Bytes()) {
		t.Fatalf("payload differs from Encode:\n got %x\nwant %x", p1, want.Bytes())
	}
	p2, _, err := d.MessagePayload()
	if err != nil {
		t.Fatalf("MessagePayload: %v", err)
	}
	p1[0] ^= 0xff
	if !bytes.Equal(p2, want.Bytes()) {
		t.Fatal("mutating one payload changed another")
	}
}

// MessagePayload checks nil, then Validate, then claims, returning
// each error unchanged.
func TestTensorMessagePayloadErrors(t *testing.T) {
	var nilDesc *protocol.TensorDescriptor
	if p, c, err := nilDesc.MessagePayload(); err != protocol.ErrTensorNoCapability || p != nil || c != "" {
		t.Fatalf("nil descriptor = (%v, %q, %v), want (nil, \"\", ErrTensorNoCapability)", p, c, err)
	}

	invalid := validTensorDescriptor()
	invalid.Capabilities = nil
	invalid.Dtype = protocol.TensorDtype(42)
	wantErr := invalid.Validate()
	if p, c, err := invalid.MessagePayload(); err == nil || err.Error() != wantErr.Error() ||
		!errors.Is(err, protocol.ErrTensorDtype) || p != nil || c != "" {
		t.Fatalf("invalid descriptor = (%v, %q, %v), want (nil, \"\", %v)", p, c, err, wantErr)
	}

	noCaps := validTensorDescriptor()
	noCaps.Capabilities = nil
	if p, c, err := noCaps.MessagePayload(); err != protocol.ErrTensorNoCapability || p != nil || c != "" {
		t.Fatalf("no claims = (%v, %q, %v), want (nil, \"\", ErrTensorNoCapability)", p, c, err)
	}
}

func BenchmarkMessagePayload(b *testing.B) {
	d := validTensorDescriptor()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, err := d.MessagePayload(); err != nil {
			b.Fatal(err)
		}
	}
}
