// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"encoding/json"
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

// captureEndpoint records every message passed to Send.
type captureEndpoint struct {
	sent chan Message
}

func (c *captureEndpoint) Send(msg Message) error {
	c.sent <- msg
	return nil
}

func (c *captureEndpoint) Receive() (Message, error) { return Message{}, nil }

func (c *captureEndpoint) Close() error { return nil }

// TestHeartbeatSenderPayloadEscapesServiceID checks that the heartbeat
// payload is valid JSON that decodes back to the configured service ID,
// even when the ID contains characters JSON must escape. A quote in the
// ID must not let it inject other fields into the payload.
func TestHeartbeatSenderPayloadEscapesServiceID(t *testing.T) {
	for _, id := range []string{
		`svc"quoted`,
		`svc\backslash`,
		`svc","status":"dead`,
		"svc\nnewline",
	} {
		ep := &captureEndpoint{sent: make(chan Message, 16)}
		sender := NewHeartbeatSender(ep, HeartbeatConfig{Interval: time.Millisecond, ServiceID: id})
		sender.Start()
		var msg Message
		select {
		case msg = <-ep.sent:
		case <-time.After(5 * time.Second):
			sender.Stop()
			t.Fatalf("no heartbeat sent for service ID %q", id)
		}
		sender.Stop()

		var hb HeartbeatEvent
		if err := json.Unmarshal(msg.Payload, &hb); err != nil {
			t.Errorf("service ID %q: payload %s is not valid JSON: %v", id, msg.Payload, err)
			continue
		}
		if hb.Service != id || hb.Status != "alive" {
			t.Errorf("service ID %q: payload %s decoded to service=%q status=%q, want service=%q status=%q",
				id, msg.Payload, hb.Service, hb.Status, id, "alive")
		}
	}
}
