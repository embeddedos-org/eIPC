// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package broker

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"github.com/embeddedos-org/eipc/core"
)

// discardEndpoint accepts every message and keeps nothing.
type discardEndpoint struct{}

func (discardEndpoint) Send(core.Message) error        { return nil }
func (discardEndpoint) Receive() (core.Message, error) { return core.Message{}, nil }
func (discardEndpoint) Close() error                   { return nil }

func routedIDs(results []RouteResult) []string {
	if results == nil {
		return nil
	}
	ids := make([]string, len(results))
	for i, r := range results {
		ids[i] = r.ServiceID
	}
	return ids
}

func TestBrokerRoute_PriorityAndTieOrder(t *testing.T) {
	b := NewBroker(nil, nil)
	prio := map[string]core.Priority{
		"a": core.PriorityP2, "b": core.PriorityP0, "c": core.PriorityP2,
		"d": core.PriorityP1, "e": core.PriorityP0,
	}
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		_ = b.Subscribe(&Subscriber{ServiceID: id, Endpoint: discardEndpoint{}, Priority: prio[id]})
	}
	b.AddRoute(core.TypeIntent, "a", "missing", "b", "c", "d", "e")
	msg := core.NewMessage(core.TypeIntent, "src", nil)

	// Targets in route order, stable-sorted by priority; unknown targets skipped.
	want := []string{"b", "e", "d", "a", "c"}
	if got := routedIDs(b.Route(msg)); !reflect.DeepEqual(got, want) {
		t.Fatalf("order: got %v, want %v", got, want)
	}

	b.RemoveRoute(core.TypeIntent, "b")
	if got, want := routedIDs(b.Route(msg)), []string{"e", "d", "a", "c"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after RemoveRoute: got %v, want %v", got, want)
	}

	// Re-subscribing an ID with a new priority takes effect.
	_ = b.Subscribe(&Subscriber{ServiceID: "c", Endpoint: discardEndpoint{}, Priority: core.PriorityP0})
	if got, want := routedIDs(b.Route(msg)), []string{"c", "e", "d", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after re-Subscribe: got %v, want %v", got, want)
	}

	// A target that subscribes after the route was added starts receiving.
	_ = b.Subscribe(&Subscriber{ServiceID: "missing", Endpoint: discardEndpoint{}, Priority: core.PriorityP1})
	if got, want := routedIDs(b.Route(msg)), []string{"c", "e", "missing", "d", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after Subscribe of target: got %v, want %v", got, want)
	}

	b.Unsubscribe("e")
	b.AddRoute(core.TypeIntent, "b")
	if got, want := routedIDs(b.Route(msg)), []string{"c", "b", "missing", "d", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after Unsubscribe/AddRoute: got %v, want %v", got, want)
	}

	// Other message types are unaffected; no route yields nil.
	if got := b.Route(core.NewMessage(core.TypeFeatures, "src", nil)); got != nil {
		t.Fatalf("expected nil for unrouted type, got %v", got)
	}
}

// referenceRoute is the routing order Route used before the snapshot
// cache: targets in route order, filtered to subscribers, then
// insertion-sorted (stable) by priority.
func referenceRoute(b *Broker, mt core.MessageType) []string {
	b.mu.RLock()
	var subs []*Subscriber
	for _, t := range b.routes[mt] {
		if sub, ok := b.subscribers[t]; ok {
			subs = append(subs, sub)
		}
	}
	b.mu.RUnlock()
	if len(subs) == 0 {
		return nil
	}
	for i := 1; i < len(subs); i++ {
		for j := i; j > 0 && subs[j].Priority < subs[j-1].Priority; j-- {
			subs[j], subs[j-1] = subs[j-1], subs[j]
		}
	}
	ids := make([]string, len(subs))
	for i, s := range subs {
		ids[i] = s.ServiceID
	}
	return ids
}

func TestBrokerRoute_MatchesReferenceOrder(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	types := []core.MessageType{core.TypeIntent, core.TypeFeatures, core.TypeAck}
	b := NewBroker(nil, nil)
	for step := 0; step < 5000; step++ {
		id := fmt.Sprintf("s%d", rng.Intn(12))
		mt := types[rng.Intn(len(types))]
		switch rng.Intn(5) {
		case 0:
			_ = b.Subscribe(&Subscriber{ServiceID: id, Endpoint: discardEndpoint{}, Priority: core.Priority(rng.Intn(4))})
		case 1:
			b.Unsubscribe(id)
		case 2:
			b.AddRoute(mt, id, fmt.Sprintf("s%d", rng.Intn(12)))
		case 3:
			b.RemoveRoute(mt, id)
		case 4:
			want := referenceRoute(b, mt)
			got := routedIDs(b.Route(core.NewMessage(mt, "src", nil)))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("step %d type %s: got %v, want %v", step, mt, got, want)
			}
		}
	}
}

func BenchmarkBrokerRoute(b *testing.B) {
	for _, n := range []int{1, 8, 64} {
		b.Run(fmt.Sprintf("subs=%d", n), func(b *testing.B) {
			br := NewBroker(nil, nil)
			targets := make([]string, n)
			for i := 0; i < n; i++ {
				id := fmt.Sprintf("svc-%d", i)
				targets[i] = id
				_ = br.Subscribe(&Subscriber{ServiceID: id, Endpoint: discardEndpoint{}, Priority: core.Priority(i % 4)})
			}
			br.AddRoute(core.TypeIntent, targets...)
			msg := core.NewMessage(core.TypeIntent, "src", []byte(`{"intent":"move_left"}`))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				br.Route(msg)
			}
		})
	}
}

func TestBrokerRoute_ConcurrentWithChanges(t *testing.T) {
	b := NewBroker(nil, nil)
	b.AddRoute(core.TypeIntent, "s0", "s1", "s2", "s3")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			id := fmt.Sprintf("s%d", i%4)
			_ = b.Subscribe(&Subscriber{ServiceID: id, Endpoint: discardEndpoint{}, Priority: core.Priority(i % 4)})
			if i%3 == 0 {
				b.Unsubscribe(id)
			}
			if i%5 == 0 {
				b.RemoveRoute(core.TypeIntent, id)
				b.AddRoute(core.TypeIntent, id)
			}
		}
	}()
	msg := core.NewMessage(core.TypeIntent, "src", nil)
	for {
		select {
		case <-done:
			return
		default:
		}
		for _, r := range b.Route(msg) {
			if r.Err != nil {
				t.Fatalf("unexpected error: %v", r.Err)
			}
		}
	}
}
