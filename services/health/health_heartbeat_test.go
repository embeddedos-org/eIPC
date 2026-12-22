// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package health

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestRecordHeartbeat_SnapshotsAreIndependent(t *testing.T) {
	svc := NewService(time.Second, time.Hour)
	svc.RecordHeartbeat("svc", "starting")
	before := svc.AllPeers()
	live := svc.LivePeers()
	if len(before) != 1 || len(live) != 1 {
		t.Fatalf("expected 1 peer, got %d all / %d live", len(before), len(live))
	}

	time.Sleep(2 * time.Millisecond)
	svc.RecordHeartbeat("svc", "ready")
	after := svc.AllPeers()

	if before[0].Status != "starting" || live[0].Status != "starting" {
		t.Fatalf("earlier snapshot changed: %+v / %+v", before[0], live[0])
	}
	if len(after) != 1 {
		t.Fatalf("expected 1 peer after update, got %d", len(after))
	}
	if after[0].ServiceID != "svc" || after[0].Status != "ready" {
		t.Fatalf("unexpected peer after update: %+v", after[0])
	}
	if !after[0].LastSeen.After(before[0].LastSeen) {
		t.Fatalf("LastSeen not advanced: before %v, after %v", before[0].LastSeen, after[0].LastSeen)
	}
}

func TestRecordHeartbeat_Concurrent(t *testing.T) {
	svc := NewService(time.Second, time.Hour)
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(2)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				svc.RecordHeartbeat(fmt.Sprintf("svc-%d", i%8), fmt.Sprintf("s%d", g))
			}
		}(g)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				for _, p := range svc.AllPeers() {
					_ = p.Status
				}
				_ = svc.LivePeers()
				_ = svc.IsAlive("svc-1")
			}
		}()
	}
	wg.Wait()
	peers := svc.AllPeers()
	if len(peers) != 8 {
		t.Fatalf("expected 8 peers, got %d", len(peers))
	}
	for _, p := range peers {
		if p.ServiceID == "" || p.Status == "" || p.LastSeen.IsZero() {
			t.Fatalf("incomplete peer: %+v", p)
		}
	}
}

func BenchmarkRecordHeartbeat(b *testing.B) {
	svc := NewService(time.Second, time.Hour)
	ids := make([]string, 64)
	for i := range ids {
		ids[i] = fmt.Sprintf("svc-%d", i)
		svc.RecordHeartbeat(ids[i], "ready")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		svc.RecordHeartbeat(ids[i%len(ids)], "ready")
	}
}
