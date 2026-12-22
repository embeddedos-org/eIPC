// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package integrity

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// TestSignKnownAnswer pins Sign to RFC 4231 test case 2.
func TestSignKnownAnswer(t *testing.T) {
	want, _ := hex.DecodeString("5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843")
	got := Sign([]byte("Jefe"), []byte("what do ya want for nothing?"))
	if !bytes.Equal(got, want) {
		t.Fatalf("Sign = %x, want %x", got, want)
	}
	got = SignParts([]byte("Jefe"), []byte("what do ya "), nil, []byte("want for nothing?"))
	if !bytes.Equal(got, want) {
		t.Fatalf("SignParts = %x, want %x", got, want)
	}
}

func TestSignPartsMatchesSign(t *testing.T) {
	key := []byte("test-key-32-bytes-long-here!!!")
	data := make([]byte, 300)
	for i := range data {
		data[i] = byte(i * 7)
	}
	for _, cut := range [][2]int{{0, 0}, {0, 300}, {16, 16}, {16, 100}, {1, 299}, {300, 300}} {
		parts := [][]byte{data[:cut[0]], data[cut[0]:cut[1]], data[cut[1]:]}
		if got, want := SignParts(key, parts...), Sign(key, data); !bytes.Equal(got, want) {
			t.Errorf("cut %v: SignParts = %x, want %x", cut, got, want)
		}
		mac := Sign(key, data)
		if !VerifyParts(key, mac, parts...) {
			t.Errorf("cut %v: VerifyParts rejected a valid MAC", cut)
		}
	}
}

func TestSignPartsNoPartsIsEmptyInput(t *testing.T) {
	key := []byte("test-key-32-bytes-long-here!!!")
	if got, want := SignParts(key), Sign(key, nil); !bytes.Equal(got, want) {
		t.Fatalf("SignParts(key) = %x, want HMAC of empty input %x", got, want)
	}
	if !VerifyParts(key, Sign(key, nil)) {
		t.Fatal("VerifyParts(key, mac) rejected the HMAC of empty input")
	}
}

func TestVerifyPartsRejects(t *testing.T) {
	key := []byte("test-key-32-bytes-long-here!!!")
	data := []byte("hello world")
	mac := Sign(key, data)

	if VerifyParts(key, mac, []byte("hello "), []byte("World")) {
		t.Error("tampered data should fail verification")
	}
	if VerifyParts([]byte("wrong-key-32-bytes-long-here!!"), mac, []byte("hello "), []byte("world")) {
		t.Error("wrong key should fail verification")
	}
	if VerifyParts(key, mac[:16], []byte("hello "), []byte("world")) {
		t.Error("truncated MAC should fail verification")
	}
	if VerifyParts(key, nil, []byte("hello "), []byte("world")) {
		t.Error("missing MAC should fail verification")
	}
}

func TestSignPartsReturnsFreshSlice(t *testing.T) {
	key := []byte("test-key-32-bytes-long-here!!!")
	a := SignParts(key, []byte("x"))
	b := SignParts(key, []byte("x"))
	a[0] ^= 0xff
	if bytes.Equal(a, b) {
		t.Fatal("SignParts results share backing storage")
	}
}

func FuzzSignParts(f *testing.F) {
	f.Add([]byte("key"), []byte("da"), []byte("ta"))
	f.Add([]byte{}, []byte{}, []byte{})

	f.Fuzz(func(t *testing.T, key, a, b []byte) {
		joined := append(append([]byte{}, a...), b...)
		mac := SignParts(key, a, b)
		if !bytes.Equal(mac, Sign(key, joined)) {
			t.Fatal("SignParts differs from Sign over the joined input")
		}
		if !VerifyParts(key, mac, a, b) || !Verify(key, joined, mac) {
			t.Fatal("MAC from SignParts did not verify")
		}
	})
}
