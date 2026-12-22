// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestRouterHandle(t *testing.T) {
	r := NewRouter()

	called := false
	r.Handle(TypeIntent, func(msg Message) (*Message, error) {
		called = true
		resp := NewMessage(TypeAck, "router", []byte("handled"))
		return &resp, nil
	})

	msg := NewMessage(TypeIntent, "test", []byte("data"))
	resp, err := r.Dispatch(msg)
	if err != nil {
		t.Fatalf("Dispatch failed: %v", err)
	}
	if !called {
		t.Error("handler was not called")
	}
	if resp == nil {
		t.Fatal("expected response, got nil")
	}
	if resp.Type != TypeAck {
		t.Errorf("expected TypeAck, got %v", resp.Type)
	}
}

func TestRouterDispatchUnregistered(t *testing.T) {
	r := NewRouter()

	msg := NewMessage(TypeIntent, "test", nil)
	resp, err := r.Dispatch(msg)
	if err != nil {
		t.Fatalf("Dispatch should not error for unregistered type: %v", err)
	}
	if resp != nil {
		t.Error("expected nil response for unregistered type")
	}
}

func TestRouterBatchPriorityOrder(t *testing.T) {
	r := NewRouter()

	var order []Priority
	r.Handle(TypeIntent, func(msg Message) (*Message, error) {
		order = append(order, msg.Priority)
		return nil, nil
	})

	messages := []Message{
		{Type: TypeIntent, Priority: PriorityP2, Source: "low", Timestamp: time.Now()},
		{Type: TypeIntent, Priority: PriorityP0, Source: "critical", Timestamp: time.Now()},
		{Type: TypeIntent, Priority: PriorityP1, Source: "normal", Timestamp: time.Now()},
	}

	r.DispatchBatch(messages)

	if len(order) != 3 {
		t.Fatalf("expected 3 dispatches, got %d", len(order))
	}
	if order[0] != PriorityP0 {
		t.Errorf("first dispatch should be P0, got P%d", order[0])
	}
	if order[1] != PriorityP1 {
		t.Errorf("second dispatch should be P1, got P%d", order[1])
	}
	if order[2] != PriorityP2 {
		t.Errorf("third dispatch should be P2, got P%d", order[2])
	}
}

// Messages that share a priority lane must reach their handlers in the
// order they were submitted. container/heap is not stable, so with Less
// comparing priority alone the P1 messages below ran as p1-e, p1-d, p1-a,
// p1-c, p1-b.
func TestRouterBatchKeepsOrderWithinPriority(t *testing.T) {
	r := NewRouter()

	var order []string
	r.Handle(TypeIntent, func(msg Message) (*Message, error) {
		order = append(order, msg.RequestID)
		return nil, nil
	})

	messages := []Message{
		{Type: TypeIntent, Priority: PriorityP1, RequestID: "p1-a"},
		{Type: TypeIntent, Priority: PriorityP2, RequestID: "p2-a"},
		{Type: TypeIntent, Priority: PriorityP1, RequestID: "p1-b"},
		{Type: TypeIntent, Priority: PriorityP0, RequestID: "p0-a"},
		{Type: TypeIntent, Priority: PriorityP1, RequestID: "p1-c"},
		{Type: TypeIntent, Priority: PriorityP2, RequestID: "p2-b"},
		{Type: TypeIntent, Priority: PriorityP1, RequestID: "p1-d"},
		{Type: TypeIntent, Priority: PriorityP0, RequestID: "p0-b"},
		{Type: TypeIntent, Priority: PriorityP1, RequestID: "p1-e"},
	}

	results := r.DispatchBatch(messages)
	if len(results) != len(messages) {
		t.Fatalf("expected %d results, got %d", len(messages), len(results))
	}

	want := []string{"p0-a", "p0-b", "p1-a", "p1-b", "p1-c", "p1-d", "p1-e", "p2-a", "p2-b"}
	if len(order) != len(want) {
		t.Fatalf("expected %d dispatches, got %d: %v", len(want), len(order), order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("dispatch order = %v, want %v", order, want)
		}
	}
}

func TestRouterMultipleHandlers(t *testing.T) {
	r := NewRouter()

	intentCalled := false
	ackCalled := false

	r.Handle(TypeIntent, func(msg Message) (*Message, error) {
		intentCalled = true
		return nil, nil
	})
	r.Handle(TypeAck, func(msg Message) (*Message, error) {
		ackCalled = true
		return nil, nil
	})

	_, _ = r.Dispatch(NewMessage(TypeIntent, "test", nil))
	_, _ = r.Dispatch(NewMessage(TypeAck, "test", nil))

	if !intentCalled {
		t.Error("intent handler not called")
	}
	if !ackCalled {
		t.Error("ack handler not called")
	}
}

// TestRouterBatchResultsAndSnapshot pins the DispatchBatch contract the
// dispatch order does not show: each result is stored at its message's
// index in the batch, an unregistered type yields a zero result, each
// handler gets its own copy (mutating it does not touch the caller's
// slice), and the batch is snapshotted before the first handler runs, so
// a handler that rewrites a later element of the caller's slice does not
// change what is dispatched.
func TestRouterBatchResultsAndSnapshot(t *testing.T) {
	r := NewRouter()
	errBoom := errors.New("boom")

	var messages []Message
	var order []string
	r.Handle(TypeIntent, func(msg Message) (*Message, error) {
		order = append(order, msg.RequestID)
		if msg.RequestID == "p0" {
			// Rewrite a message that has not been dispatched yet.
			messages[0].RequestID = "rewritten"
			messages[0].Priority = PriorityP0
		}
		msg.Source = "mutated-by-handler"
		if msg.Priority == PriorityP3 {
			return nil, errBoom
		}
		return &Message{RequestID: "resp-" + msg.RequestID}, nil
	})

	messages = []Message{
		{Type: TypeIntent, Priority: PriorityP2, RequestID: "p2", Source: "s"},
		{Type: TypeIntent, Priority: PriorityP0, RequestID: "p0", Source: "s"},
		{Type: TypeHeartbeat, Priority: PriorityP1, RequestID: "unregistered", Source: "s"},
		{Type: TypeIntent, Priority: PriorityP3, RequestID: "p3", Source: "s"},
	}

	results := r.DispatchBatch(messages)

	if got, want := fmt.Sprint(order), "[p0 p2 p3]"; got != want {
		t.Fatalf("dispatch order = %s, want %s", got, want)
	}
	if len(results) != 4 {
		t.Fatalf("expected 4 results, got %d", len(results))
	}
	if results[0].Err != nil || results[0].Response == nil || results[0].Response.RequestID != "resp-p2" {
		t.Errorf("results[0] = %+v, want response resp-p2", results[0])
	}
	if results[1].Err != nil || results[1].Response == nil || results[1].Response.RequestID != "resp-p0" {
		t.Errorf("results[1] = %+v, want response resp-p0", results[1])
	}
	if results[2].Err != nil || results[2].Response != nil {
		t.Errorf("results[2] = %+v, want zero result for unregistered type", results[2])
	}
	if !errors.Is(results[3].Err, errBoom) || results[3].Response != nil {
		t.Errorf("results[3] = %+v, want errBoom", results[3])
	}
	for i, m := range messages {
		if m.Source != "s" {
			t.Errorf("messages[%d].Source = %q: handler mutation reached the caller's slice", i, m.Source)
		}
	}
}

func TestRouterBatchEmpty(t *testing.T) {
	r := NewRouter()
	for _, batch := range [][]Message{nil, {}} {
		results := r.DispatchBatch(batch)
		if results == nil || len(results) != 0 {
			t.Errorf("DispatchBatch(%#v) = %#v, want non-nil empty slice", batch, results)
		}
	}
}
