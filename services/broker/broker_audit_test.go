// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package broker

import (
	"errors"
	"sort"
	"sync"
	"testing"

	"github.com/embeddedos-org/eipc/core"
	"github.com/embeddedos-org/eipc/services/audit"
)

type recordingLogger struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (r *recordingLogger) Log(e audit.Entry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, e)
	return nil
}

func (r *recordingLogger) Close() error { return nil }

type failingEndpoint struct{ mockEndpoint }

func (f *failingEndpoint) Send(core.Message) error { return errors.New("link down") }

// Fanout delivers to every subscriber, so every delivery must reach the
// audit trail exactly as it does for Route.
func TestBrokerFanoutAuditsEachDelivery(t *testing.T) {
	log := &recordingLogger{}
	b := NewBroker(nil, log)
	_ = b.Subscribe(&Subscriber{ServiceID: "svc.ok", Endpoint: &mockEndpoint{}})
	_ = b.Subscribe(&Subscriber{ServiceID: "svc.down", Endpoint: &failingEndpoint{}})

	msg := core.Message{Type: core.TypeIntent, Source: "eni.min", RequestID: "req-7"}
	b.Fanout(msg)

	if len(log.entries) != 2 {
		t.Fatalf("Fanout wrote %d audit entries, want 2", len(log.entries))
	}
	sort.Slice(log.entries, func(i, j int) bool { return log.entries[i].Target < log.entries[j].Target })
	down, ok := log.entries[0], log.entries[1]
	if ok.Target != "svc.ok" || ok.Decision != "delivered" || ok.Result != "ok" {
		t.Errorf("ok entry = %+v", ok)
	}
	if down.Target != "svc.down" || down.Decision != "failed" || down.Result != "link down" {
		t.Errorf("failed entry = %+v", down)
	}
	for _, e := range log.entries {
		if e.RequestID != "req-7" || e.Source != "eni.min" || e.Action != string(core.TypeIntent) {
			t.Errorf("entry does not identify the message: %+v", e)
		}
	}
}

// Route's audit entries are unchanged by the refactor.
func TestBrokerRouteAuditUnchanged(t *testing.T) {
	log := &recordingLogger{}
	b := NewBroker(nil, log)
	_ = b.Subscribe(&Subscriber{ServiceID: "svc.ok", Endpoint: &mockEndpoint{}})
	b.AddRoute(core.TypeIntent, "svc.ok")
	b.Route(core.Message{Type: core.TypeIntent, Source: "s", RequestID: "r"})
	if len(log.entries) != 1 || log.entries[0].Decision != "delivered" || log.entries[0].Target != "svc.ok" {
		t.Fatalf("Route audit entries = %+v", log.entries)
	}
}
