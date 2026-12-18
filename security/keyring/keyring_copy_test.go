// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package keyring

import (
	"bytes"
	"sync"
	"testing"
)

// Store copies the caller's key; the entries returned by Lookup, Generate
// and Rotate must not alias the stored key either.
func TestReturnedEntriesDoNotAliasStoredKey(t *testing.T) {
	kr := New()
	orig := bytes.Repeat([]byte{0x5A}, 32)
	if err := kr.Store("k", orig, 0); err != nil {
		t.Fatal(err)
	}

	got, err := kr.Lookup("k")
	if err != nil {
		t.Fatal(err)
	}
	for i := range got.Key {
		got.Key[i] = 0 // e.g. a caller zeroing its copy after use
	}
	again, _ := kr.Lookup("k")
	if !bytes.Equal(again.Key, orig) {
		t.Fatalf("zeroing the key returned by Lookup changed the stored key: %x", again.Key)
	}

	gen, _ := kr.Generate("g", 32, 0)
	want := append([]byte(nil), gen.Key...)
	gen.Key[0] ^= 0xFF
	if g2, _ := kr.Lookup("g"); !bytes.Equal(g2.Key, want) {
		t.Fatal("modifying the entry returned by Generate changed the stored key")
	}

	rot, _ := kr.Rotate("g", 32, 0)
	want = append([]byte(nil), rot.Key...)
	rot.Key[0] ^= 0xFF
	if r2, _ := kr.Lookup("g"); !bytes.Equal(r2.Key, want) {
		t.Fatal("modifying the entry returned by Rotate changed the stored key")
	}
}

// Reading an entry obtained from Lookup while another goroutine revokes the
// key must not be a data race (run with -race).
func TestLookupEntryReadDoesNotRaceWithRevoke(t *testing.T) {
	kr := New()
	_ = kr.Store("k", []byte("0123456789abcdef0123456789abcdef"), 0)
	e, err := kr.Lookup("k")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _ = kr.Revoke("k") }()
	go func() { defer wg.Done(); _ = e.Revoked }()
	wg.Wait()
	if _, err := kr.Lookup("k"); err == nil {
		t.Fatal("key should be revoked")
	}
}
