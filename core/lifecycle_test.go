// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func TestNewHeartbeatSenderDefaultsNonPositiveInterval(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second} {
		sender := NewHeartbeatSender(nil, HeartbeatConfig{Interval: interval})
		if got, want := sender.config.Interval, 5*time.Second; got != want {
			t.Errorf("NewHeartbeatSender interval = %s for input %s, want %s", got, interval, want)
		}
	}
}

// TestHeartbeatSenderStartDoesNotPanicOnNonPositiveInterval asserts the fix
// through the public interface. Start() runs time.NewTicker inside the
// goroutine it launches, so a panic there cannot be observed with recover()
// in the calling goroutine -- it terminates the whole test binary. The
// behaviour is therefore asserted in a subprocess, which is the standard
// library's pattern for crash assertions.
func TestHeartbeatSenderStartDoesNotPanicOnNonPositiveInterval(t *testing.T) {
	if os.Getenv("EIPC_HEARTBEAT_SUBPROCESS") == "1" {
		sender := NewHeartbeatSender(nil, HeartbeatConfig{Interval: -time.Second})
		sender.Start()
		time.Sleep(50 * time.Millisecond)
		sender.Stop()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.count=1")
	cmd.Env = append(os.Environ(), "EIPC_HEARTBEAT_SUBPROCESS=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Start() with a non-positive interval did not survive: %v\n%s", err, out)
	}
}

// blockingEndpoint blocks every Send until release is closed and tracks
// how many Sends are in progress at once.
type blockingEndpoint struct {
	release  chan struct{}
	mu       sync.Mutex
	inFlight int
	maxSeen  int
}

func (b *blockingEndpoint) Send(Message) error {
	b.mu.Lock()
	b.inFlight++
	if b.inFlight > b.maxSeen {
		b.maxSeen = b.inFlight
	}
	b.mu.Unlock()
	<-b.release
	b.mu.Lock()
	b.inFlight--
	b.mu.Unlock()
	return nil
}

func (b *blockingEndpoint) Receive() (Message, error) { return Message{}, nil }

func (b *blockingEndpoint) Close() error { return nil }

func (b *blockingEndpoint) counts() (inFlight, maxSeen int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.inFlight, b.maxSeen
}

// TestHeartbeatSenderStartTwiceRunsOneLoop checks that a second Start
// does not launch a second heartbeat loop. One loop can have at most one
// Send in progress, so two concurrent Sends mean two loops.
func TestHeartbeatSenderStartTwiceRunsOneLoop(t *testing.T) {
	ep := &blockingEndpoint{release: make(chan struct{})}
	sender := NewHeartbeatSender(ep, HeartbeatConfig{Interval: time.Millisecond, ServiceID: "svc"})
	sender.Start()
	sender.Start()
	defer func() {
		sender.Stop()
		close(ep.release)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if inFlight, _ := ep.counts(); inFlight >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no heartbeat sent")
		}
		time.Sleep(time.Millisecond)
	}
	// Give a second loop, if any, many ticks to reach Send as well.
	time.Sleep(200 * time.Millisecond)
	if _, maxSeen := ep.counts(); maxSeen != 1 {
		t.Fatalf("%d heartbeat Sends in progress at once after Start was called twice, want 1", maxSeen)
	}
}
