// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"bytes"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
	"github.com/embeddedos-org/eipc/security/integrity"
)

// TestMACPoolMatchesIntegrity checks sign and verify against the
// integrity package for keys shorter than, equal to and longer than the
// SHA-256 block, and reuses each pooled state across inputs so a state
// that was not rewound would produce a wrong MAC.
func TestMACPoolMatchesIntegrity(t *testing.T) {
	keys := [][]byte{nil, {}, []byte("k"), bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{9}, 64), bytes.Repeat([]byte{3}, 100)}
	for _, key := range keys {
		p := newMACPool(key)
		for _, size := range []int{0, 1, 55, 64, 65, 1000} {
			data := bytes.Repeat([]byte{byte(size)}, size)
			want := integrity.Sign(key, data)
			if got := p.sign(data); !bytes.Equal(got, want) {
				t.Fatalf("key len %d, size %d: sign = %x, want %x", len(key), size, got, want)
			}
			if got := p.sign(data[:size/2], data[size/2:]); !bytes.Equal(got, want) {
				t.Fatalf("key len %d, size %d: sign over two parts = %x, want %x", len(key), size, got, want)
			}
			if !p.verify(want, data) {
				t.Fatalf("key len %d, size %d: verify rejected a valid MAC", len(key), size)
			}
			bad := append([]byte{}, want...)
			bad[len(bad)-1] ^= 1
			if p.verify(bad, data) {
				t.Fatalf("key len %d, size %d: verify accepted a wrong MAC", len(key), size)
			}
			if p.verify(want[:16], data) || p.verify(nil, data) {
				t.Fatalf("key len %d, size %d: verify accepted a short MAC", len(key), size)
			}
		}
		if got, want := p.sign(), integrity.Sign(key, nil); !bytes.Equal(got, want) {
			t.Fatalf("key len %d: sign of no parts = %x, want HMAC of empty input %x", len(key), got, want)
		}
	}
}

func TestMACPoolSignReturnsFreshSlice(t *testing.T) {
	p := newMACPool([]byte("fresh-key"))
	a := p.sign([]byte("x"))
	b := p.sign([]byte("x"))
	a[0] ^= 0xff
	if bytes.Equal(a, b) {
		t.Fatal("sign results share backing storage")
	}
}

func TestMACPoolConcurrent(t *testing.T) {
	key := []byte("concurrent-key-32-bytes-long-ab!")
	p := newMACPool(key)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				data := []byte(fmt.Sprintf("goroutine %d message %d", g, i))
				mac := p.sign(data)
				if !bytes.Equal(mac, integrity.Sign(key, data)) || !p.verify(mac, data) {
					errs <- fmt.Errorf("goroutine %d message %d: wrong MAC", g, i)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// chanConn is a goroutine-safe in-memory transport.Connection.
type chanConn struct {
	frames chan *protocol.Frame
}

func (c *chanConn) Send(frame *protocol.Frame) error {
	c.frames <- frame
	return nil
}

func (c *chanConn) Receive() (*protocol.Frame, error) {
	return <-c.frames, nil
}

func (c *chanConn) RemoteAddr() string                { return "chan" }
func (c *chanConn) SetReadDeadline(_ time.Time) error { return nil }
func (c *chanConn) Close() error                      { return nil }

// TestClientEndpointConcurrentSendReceive runs the unlocked
// ClientEndpoint Send and Receive paths from many goroutines at once.
func TestClientEndpointConcurrentSendReceive(t *testing.T) {
	const goroutines, perGoroutine = 8, 50
	conn := &chanConn{frames: make(chan *protocol.Frame, goroutines*perGoroutine)}
	key := []byte("concurrent-key-32-bytes-long-ab!")
	sender := NewClientEndpoint(conn, protocol.DefaultCodec(), key, "sess")
	receiver := NewClientEndpoint(conn, protocol.DefaultCodec(), key, "sess")

	var wg sync.WaitGroup
	errs := make(chan error, 2*goroutines)
	for g := 0; g < goroutines; g++ {
		wg.Add(2)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				payload := []byte(fmt.Sprintf(`{"g":%d,"i":%d}`, g, i))
				if err := sender.Send(Message{Type: TypeIntent, Source: "c", Payload: payload}); err != nil {
					errs <- err
					return
				}
			}
		}(g)
		go func() {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				if _, err := receiver.Receive(); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
