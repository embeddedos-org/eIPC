// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package auth

import (
	"bytes"
	"testing"
)

func TestSharedSecretReturnsCopy(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	want := bytes.Clone(secret)
	a := NewAuthenticator(secret, map[string][]string{"svc": {"ui:control"}})

	got := a.SharedSecret()
	if !bytes.Equal(got, want) {
		t.Fatalf("SharedSecret: got %x, want %x", got, want)
	}

	// A caller wiping its copy of the key after use must not change the
	// key the authenticator verifies with.
	for i := range got {
		got[i] = 0
	}

	if again := a.SharedSecret(); !bytes.Equal(again, want) {
		t.Errorf("SharedSecret after caller wiped the returned slice: got %x, want %x", again, want)
	}
	challengeAuth(t, a, want, "svc")
}

func TestNewAuthenticatorCopiesSecret(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	want := bytes.Clone(secret)
	a := NewAuthenticator(secret, map[string][]string{"svc": {"ui:control"}})

	// The caller wiping its own buffer after construction must not change
	// the key the authenticator verifies with.
	for i := range secret {
		secret[i] = 0
	}

	if got := a.SharedSecret(); !bytes.Equal(got, want) {
		t.Errorf("SharedSecret after caller wiped its buffer: got %x, want %x", got, want)
	}
	challengeAuth(t, a, want, "svc")
}
