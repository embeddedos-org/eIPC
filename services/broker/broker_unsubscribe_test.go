// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package broker

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/core"
)

// nopEndpoint accepts every message and keeps nothing, so it can be
// used from benchmarks and concurrent tests.
type nopEndpoint struct{}

func (nopEndpoint) Send(core.Message) error        { return nil }
func (nopEndpoint) Receive() (core.Message, error) { return core.Message{}, nil }
func (nopEndpoint) Close() error                   { return nil }

// blockingCloseEndpoint blocks in Close until release is closed, and
// signals started when Close is entered.
type blockingCloseEndpoint struct {
	nopEndpoint
	started chan struct{}
	release chan struct{}
	closes  atomic.Int32
}

func (e *blockingCloseEndpoint) Close() error {
	e.closes.Add(1)
	close(e.started)
	<-e.release
	return nil
}

// sleepCloseEndpoint simulates an endpoint whose Close does I/O.
type sleepCloseEndpoint struct {
	nopEndpoint
	d time.Duration
}

func (e sleepCloseEndpoint) Close() error {
	time.Sleep(e.d)
	return nil
}

func TestBrokerUnsubscribe_SlowCloseDoesNotBlockRoute(t *testing.T) {
	b := NewBroker(nil, nil)
	_ = b.Subscribe(&Subscriber{ServiceID: "fast", Endpoint: nopEndpoint{}})
	slow := &blockingCloseEndpoint{started: make(chan struct{}), release: make(chan struct{})}
	_ = b.Subscribe(&Subscriber{ServiceID: "slow", Endpoint: slow})
	b.AddRoute(core.TypeIntent, "fast", "slow")

	unsubDone := make(chan struct{})
	go func() {
		b.Unsubscribe("slow")
		close(unsubDone)
	}()
	<-slow.started

	routed := make(chan []RouteResult, 1)
	go func() {
		routed <- b.Route(core.NewMessage(core.TypeIntent, "src", nil))
	}()
	select {
	case res := <-routed:
		if len(res) != 1 || res[0].ServiceID != "fast" {
			t.Fatalf("expected delivery to fast only, got %+v", res)
		}
	case <-time.After(5 * time.Second):
		close(slow.release)
		t.Fatal("Route blocked while Unsubscribe was closing an endpoint")
	}

	select {
	case <-unsubDone:
		t.Fatal("Unsubscribe returned before Close finished")
	default:
	}
	close(slow.release)
	<-unsubDone

	if n := slow.closes.Load(); n != 1 {
		t.Fatalf("expected Close called once, got %d", n)
	}
	subs := b.Subscribers()
	if len(subs) != 1 || subs[0] != "fast" {
		t.Fatalf("expected only fast subscribed, got %v", subs)
	}
}

func TestBrokerUnsubscribe_ConcurrentClosesOnce(t *testing.T) {
	b := NewBroker(nil, nil)
	ep := &countingCloseEndpoint{}
	_ = b.Subscribe(&Subscriber{ServiceID: "svc", Endpoint: ep})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.Unsubscribe("svc")
		}()
	}
	wg.Wait()
	if n := ep.closes.Load(); n != 1 {
		t.Fatalf("expected Close called once, got %d", n)
	}
	b.Unsubscribe("unknown")
	if len(b.Subscribers()) != 0 {
		t.Fatal("expected 0 subscribers")
	}
}

type countingCloseEndpoint struct {
	nopEndpoint
	closes atomic.Int32
}

func (e *countingCloseEndpoint) Close() error {
	e.closes.Add(1)
	return nil
}

// BenchmarkRouteDuringSlowUnsubscribe measures Route while another
// goroutine repeatedly subscribes and unsubscribes an endpoint whose
// Close takes about 200µs.
func BenchmarkRouteDuringSlowUnsubscribe(b *testing.B) {
	br := NewBroker(nil, nil)
	_ = br.Subscribe(&Subscriber{ServiceID: "fast", Endpoint: nopEndpoint{}})
	br.AddRoute(core.TypeIntent, "fast")
	msg := core.NewMessage(core.TypeIntent, "src", nil)

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = br.Subscribe(&Subscriber{ServiceID: "slow", Endpoint: sleepCloseEndpoint{d: 200 * time.Microsecond}})
			br.Unsubscribe("slow")
		}
	}()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		br.Route(msg)
	}
	b.StopTimer()
	close(stop)
	<-done
}
