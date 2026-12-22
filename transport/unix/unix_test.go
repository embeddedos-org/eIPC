// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

//go:build !windows

package unix

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func tempSocketPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	return filepath.Join(dir, "test.sock")
}

func TestRoundTrip(t *testing.T) {
	sockPath := tempSocketPath(t)
	defer os.Remove(sockPath)

	serverTr := New()
	if err := serverTr.Listen(sockPath); err != nil {
		t.Fatalf("Listen failed: %v", err)
	}
	defer serverTr.Close()

	if addr := serverTr.Addr(); addr == "" {
		t.Fatal("Addr() returned empty after Listen")
	}

	errCh := make(chan error, 1)
	dataCh := make(chan string, 1)
	go func() {
		conn, err := serverTr.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer conn.Close()
		dataCh <- conn.RemoteAddr()
	}()

	clientTr := New()
	clientConn, err := clientTr.Dial(sockPath)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	defer clientConn.Close()

	select {
	case <-dataCh:
	case err := <-errCh:
		t.Fatalf("Accept failed: %v", err)
	}
}

func TestAcceptBeforeListen(t *testing.T) {
	tr := New()

	_, err := tr.Accept()
	if err == nil {
		t.Fatal("expected error when accepting without listening")
	}
}

func TestCloseWithoutListen(t *testing.T) {
	tr := New()
	if err := tr.Close(); err != nil {
		t.Fatalf("Close without listen should not error: %v", err)
	}
}

func TestAddrBeforeListen(t *testing.T) {
	tr := New()
	if addr := tr.Addr(); addr != "" {
		t.Errorf("Addr before listen should be empty, got %q", addr)
	}
}

func TestDialAndAccept(t *testing.T) {
	sockPath := tempSocketPath(t)
	defer os.Remove(sockPath)

	tr := New()
	if err := tr.Listen(sockPath); err != nil {
		t.Fatalf("Listen failed: %v", err)
	}
	defer tr.Close()

	doneCh := make(chan struct{}, 1)
	go func() {
		conn, err := tr.Accept()
		if err != nil {
			t.Errorf("Accept failed: %v", err)
			return
		}
		conn.Close()
		doneCh <- struct{}{}
	}()

	conn, err := tr.Dial(sockPath)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	conn.Close()
	<-doneCh
}

// Listen on a transport that is already listening must not leak the
// previous listener: before the fix the old socket stayed open, still
// accepting connections, with nothing left able to close it.
func TestListenTwiceClosesPreviousListener(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.sock")
	second := filepath.Join(dir, "second.sock")

	tr := New()
	if err := tr.Listen(first); err != nil {
		t.Fatalf("first Listen: %v", err)
	}
	if err := tr.Listen(second); err != nil {
		t.Fatalf("second Listen: %v", err)
	}
	defer tr.Close()

	if got := tr.Addr(); got != second {
		t.Fatalf("Addr after second Listen = %q, want %q", got, second)
	}

	conn, err := net.Dial("unix", first)
	if err == nil {
		conn.Close()
		t.Fatalf("first listener %s is still open after the second Listen", first)
	}
}
