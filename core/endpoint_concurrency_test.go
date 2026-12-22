// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
)

// TestClientEndpointConcurrentSendKeepsFramesInSequenceOrder sends from
// several goroutines at once, as an application does while a
// HeartbeatSender runs in the background. Every frame must arrive intact
// and in the order of its sequence number: the sequence number is taken
// and the frame written as one step.
func TestClientEndpointConcurrentSendKeepsFramesInSequenceOrder(t *testing.T) {
	clientConn, serverConn := setupTCPPair(t)
	defer clientConn.Close()
	defer serverConn.Close()

	const senders = 8
	const perSender = 200
	const total = senders * perSender

	c := protocol.DefaultCodec()
	clientEP := NewClientEndpoint(clientConn, c, []byte("test-secret-key-for-hmac-256bit!"), "session-concurrent")

	// A corrupted stream can leave Receive waiting for bytes that never
	// come, so bound it with a deadline and close both ends on failure
	// to release any blocked senders.
	if err := serverConn.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		var last uint64
		outOfOrder := 0
		var firstOutOfOrder string
		for i := 0; i < total; i++ {
			frame, err := serverConn.Receive()
			if err == nil {
				var hdr protocol.Header
				err = c.Unmarshal(frame.Header, &hdr)
				if err == nil {
					if hdr.Sequence != last+1 {
						if outOfOrder == 0 {
							firstOutOfOrder = fmt.Sprintf("frame %d: sequence %d arrived after %d", i, hdr.Sequence, last)
						}
						outOfOrder++
					}
					last = hdr.Sequence
				}
			}
			if err != nil {
				clientConn.Close()
				serverConn.Close()
				done <- fmt.Errorf("receive of frame %d of %d failed (stream corrupted): %w", i, total, err)
				return
			}
		}
		if outOfOrder > 0 {
			done <- fmt.Errorf("%d of %d frames arrived out of sequence order; first: %s", outOfOrder, total, firstOutOfOrder)
			return
		}
		done <- nil
	}()

	var wg sync.WaitGroup
	for s := 0; s < senders; s++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perSender; i++ {
				if err := clientEP.Send(NewMessage(TypeIntent, "svc", []byte(`{"n":1}`))); err != nil {
					return
				}
			}
		}()
	}
	wg.Wait()

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
