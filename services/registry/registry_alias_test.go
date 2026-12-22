// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package registry

import (
	"sync"
	"testing"

	"github.com/embeddedos-org/eipc/core"
)

func aliasTestInfo() ServiceInfo {
	return ServiceInfo{
		ServiceID:    "svc.a",
		Capabilities: []string{"ui:control"},
		Versions:     []uint16{1},
		MessageTypes: []core.MessageType{core.TypeIntent},
		Priority:     core.PriorityP0,
	}
}

func TestRegisterCopiesCallerSlices(t *testing.T) {
	reg := NewRegistry()
	info := aliasTestInfo()
	if err := reg.Register(info); err != nil {
		t.Fatalf("Register: %v", err)
	}

	info.Capabilities[0] = "device:write"
	info.Versions[0] = 9
	info.MessageTypes[0] = core.TypeAck

	if got := reg.FindByCapability("ui:control"); len(got) != 1 {
		t.Errorf("FindByCapability(ui:control): got %d services, want 1 after the caller changed its own slice", len(got))
	}
	if got := reg.FindByCapability("device:write"); len(got) != 0 {
		t.Errorf("FindByCapability(device:write): got %d services, want 0; the caller's slice is aliased by the registry", len(got))
	}
	stored, err := reg.Lookup("svc.a")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if stored.Versions[0] != 1 || stored.MessageTypes[0] != core.TypeIntent {
		t.Errorf("stored entry changed through the caller's slices: versions=%v types=%v", stored.Versions, stored.MessageTypes)
	}
}

func TestLookupReturnsCopy(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(aliasTestInfo()); err != nil {
		t.Fatalf("Register: %v", err)
	}

	got, err := reg.Lookup("svc.a")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	got.Priority = core.PriorityP3
	got.Capabilities[0] = "device:write"

	again, err := reg.Lookup("svc.a")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if again.Priority != core.PriorityP0 {
		t.Errorf("Priority: got %v, want %v; Lookup returned the stored entry", again.Priority, core.PriorityP0)
	}
	if again.Capabilities[0] != "ui:control" {
		t.Errorf("Capabilities[0]: got %q, want %q; Lookup returned the stored slice", again.Capabilities[0], "ui:control")
	}
}

func TestListAndFindReturnCopies(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(aliasTestInfo()); err != nil {
		t.Fatalf("Register: %v", err)
	}

	reg.List()[0].Capabilities[0] = "from-list"
	got, err := reg.Lookup("svc.a")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if got.Capabilities[0] != "ui:control" {
		t.Errorf("Capabilities[0]: got %q, want %q; List returned the stored slice", got.Capabilities[0], "ui:control")
	}

	found := reg.FindByCapability(got.Capabilities[0])
	if len(found) != 1 {
		t.Fatalf("FindByCapability(%q): got %d services, want 1", got.Capabilities[0], len(found))
	}
	found[0].Versions[0] = 7
	got, err = reg.Lookup("svc.a")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if got.Versions[0] != 1 {
		t.Errorf("Versions[0]: got %d, want 1; FindByCapability returned the stored slice", got.Versions[0])
	}
}

// TestLookupResultConcurrentMutation changes a Lookup result while other
// goroutines read the registry. Run with -race to check that the result
// shares no memory with the registry.
func TestLookupResultConcurrentMutation(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(aliasTestInfo()); err != nil {
		t.Fatalf("Register: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			info, err := reg.Lookup("svc.a")
			if err != nil {
				t.Errorf("Lookup: %v", err)
				return
			}
			info.Priority = core.PriorityP3
			info.Capabilities[0] = "ui:control"
		}()
		go func() {
			defer wg.Done()
			_ = reg.FindByCapability("ui:control")
			_ = reg.List()
		}()
	}
	wg.Wait()
}
