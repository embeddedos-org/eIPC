// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

//go:build windows

package windows

import (
	"net"
	"testing"
	"time"
)

// Listen on a transport that is already listening must not leak the
// previous listener: before the fix the old socket stayed open (and
// kept accepting TCP handshakes) with nothing left able to close it.
func TestListenTwiceClosesPreviousListener(t *testing.T) {
	tr := New()
	if err := tr.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("first Listen: %v", err)
	}
	first := tr.Addr()

	if err := tr.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("second Listen: %v", err)
	}
	defer tr.Close()

	if second := tr.Addr(); second == first {
		t.Fatalf("second Listen kept the first address %s", first)
	}

	conn, err := net.DialTimeout("tcp", first, 5*time.Second)
	if err == nil {
		conn.Close()
		t.Fatalf("first listener %s is still open after the second Listen", first)
	}
}

// A failed Listen must leave the current listener in place.
func TestListenFailureKeepsListener(t *testing.T) {
	tr := New()
	if err := tr.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer tr.Close()
	addr := tr.Addr()

	if err := tr.Listen(addr); err == nil {
		t.Fatal("expected Listen on an address already in use to fail")
	}
	if got := tr.Addr(); got != addr {
		t.Fatalf("Addr after failed Listen = %q, want %q", got, addr)
	}

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("listener closed by failed Listen: %v", err)
	}
	conn.Close()
}
