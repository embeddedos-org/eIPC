// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"os"
	"os/exec"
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
