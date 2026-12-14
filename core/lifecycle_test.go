// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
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
