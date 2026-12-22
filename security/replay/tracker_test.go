// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package replay

import (
	"math/rand"
	"testing"
)

func TestTrackerFirstCheck(t *testing.T) {
	tr := NewTracker(0) // default window size

	err := tr.Check(1)
	if err != nil {
		t.Fatalf("first check should pass: %v", err)
	}
}

func TestTrackerDuplicateRejection(t *testing.T) {
	tr := NewTracker(0)

	err := tr.Check(1)
	if err != nil {
		t.Fatalf("first check should pass: %v", err)
	}

	err = tr.Check(1)
	if err == nil {
		t.Fatal("expected ErrReplay for duplicate sequence")
	}
	if err != ErrReplay {
		t.Fatalf("expected ErrReplay, got: %v", err)
	}
}

func TestTrackerSlidingWindow(t *testing.T) {
	windowSize := 8
	tr := NewTracker(windowSize)

	// Fill window with sequential values
	for i := uint64(1); i <= uint64(windowSize); i++ {
		if err := tr.Check(i); err != nil {
			t.Fatalf("Check(%d) should pass: %v", i, err)
		}
	}

	// All values in window should be rejected as duplicates
	for i := uint64(1); i <= uint64(windowSize); i++ {
		if err := tr.Check(i); err == nil {
			t.Errorf("Check(%d) should fail as duplicate", i)
		}
	}

	// Next value after window should pass
	if err := tr.Check(uint64(windowSize) + 1); err != nil {
		t.Fatalf("Check(%d) should pass: %v", windowSize+1, err)
	}
}

func TestTrackerOutOfOrderWithinWindow(t *testing.T) {
	tr := NewTracker(16)

	// Process some out-of-order sequences
	if err := tr.Check(5); err != nil {
		t.Fatalf("Check(5) should pass: %v", err)
	}
	if err := tr.Check(3); err != nil {
		t.Fatalf("Check(3) should pass: %v", err)
	}
	if err := tr.Check(7); err != nil {
		t.Fatalf("Check(7) should pass: %v", err)
	}

	// Duplicates should still be rejected
	if err := tr.Check(5); err == nil {
		t.Fatal("Check(5) should fail as duplicate")
	}
	if err := tr.Check(3); err == nil {
		t.Fatal("Check(3) should fail as duplicate")
	}
}

func TestTrackerReset(t *testing.T) {
	tr := NewTracker(0)

	if err := tr.Check(1); err != nil {
		t.Fatalf("Check(1) should pass: %v", err)
	}
	if err := tr.Check(1); err == nil {
		t.Fatal("duplicate should be rejected before reset")
	}

	tr.Reset()

	if err := tr.Check(1); err != nil {
		t.Fatalf("Check(1) should pass after reset: %v", err)
	}
}

func TestTrackerDefaultWindowSize(t *testing.T) {
	tr := NewTracker(0) // should default to 128

	// Should be able to track at least 128 unique sequence numbers
	for i := uint64(1); i <= 128; i++ {
		if err := tr.Check(i); err != nil {
			t.Fatalf("Check(%d) should pass within default window: %v", i, err)
		}
	}
}

func TestTrackerGarbageCollection(t *testing.T) {
	windowSize := 4
	tr := NewTracker(windowSize)

	// Fill window and advance well beyond
	for i := uint64(1); i <= 20; i++ {
		if err := tr.Check(i); err != nil {
			t.Fatalf("Check(%d) should pass: %v", i, err)
		}
	}

	// Old sequence numbers far outside the window should either
	// be rejected (as too old) or cleaned up by GC
	err := tr.Check(1)
	if err == nil {
		t.Fatal("very old sequence number should be rejected")
	}
}

func TestTrackerSequentialUsage(t *testing.T) {
	tr := NewTracker(32)

	for i := uint64(1); i <= 100; i++ {
		if err := tr.Check(i); err != nil {
			t.Fatalf("sequential Check(%d) should pass: %v", i, err)
		}
	}
}

// referenceTracker is the Check algorithm as it was before cleanup was
// amortized: it prunes the seen set on every new maximum. It is kept here
// only to prove the current Tracker makes the same accept/reject decisions.
type referenceTracker struct {
	maxSeen    uint64
	windowSize uint64
	seen       map[uint64]struct{}
}

func newReferenceTracker(windowSize int) *referenceTracker {
	ws := uint64(windowSize)
	if ws == 0 {
		ws = defaultWindowSize
	}
	return &referenceTracker{windowSize: ws, seen: make(map[uint64]struct{})}
}

func (t *referenceTracker) Check(seq uint64) error {
	if seq == 0 {
		return ErrReplay
	}
	if seq > t.maxSeen {
		t.maxSeen = seq
		cutoff := uint64(0)
		if t.maxSeen > t.windowSize {
			cutoff = t.maxSeen - t.windowSize
		}
		for s := range t.seen {
			if s < cutoff {
				delete(t.seen, s)
			}
		}
		t.seen[seq] = struct{}{}
		return nil
	}
	if t.maxSeen-seq > t.windowSize {
		return ErrReplay
	}
	if _, exists := t.seen[seq]; exists {
		return ErrReplay
	}
	t.seen[seq] = struct{}{}
	return nil
}

// nextTestSeq draws the next sequence number for the differential test:
// a mix of in-order, small and large jumps ahead, out-of-order within and
// just outside the window, exact duplicates, very old values and zero.
func nextTestSeq(rng *rand.Rand, maxSeen, window uint64) uint64 {
	switch rng.Intn(10) {
	case 0, 1, 2:
		return maxSeen + 1
	case 3:
		return maxSeen + 1 + uint64(rng.Intn(int(window)*3+1))
	case 4, 5:
		back := uint64(rng.Intn(int(window) + 3))
		if back > maxSeen {
			return maxSeen
		}
		return maxSeen - back
	case 6:
		return maxSeen
	case 7:
		if maxSeen == 0 {
			return 0
		}
		return uint64(rng.Int63n(int64(maxSeen))) + 1
	case 8:
		return 0
	default:
		return maxSeen + uint64(rng.Intn(4))
	}
}

func TestTrackerMatchesReference(t *testing.T) {
	for _, window := range []int{0, 1, 2, 4, 7, 32, 128} {
		for seed := int64(1); seed <= 20; seed++ {
			rng := rand.New(rand.NewSource(seed))
			got := NewTracker(window)
			want := newReferenceTracker(window)
			for i := 0; i < 5000; i++ {
				seq := nextTestSeq(rng, want.maxSeen, want.windowSize)
				gotErr := got.Check(seq)
				wantErr := want.Check(seq)
				if gotErr != wantErr {
					t.Fatalf("window %d seed %d step %d: Check(%d) = %v, reference = %v",
						window, seed, i, seq, gotErr, wantErr)
				}
				if got.maxSeen != want.maxSeen {
					t.Fatalf("window %d seed %d step %d: maxSeen %d, reference %d",
						window, seed, i, got.maxSeen, want.maxSeen)
				}
			}
		}
	}
}

func TestTrackerSeenStaysBounded(t *testing.T) {
	const window = 16
	tr := NewTracker(window)
	// Never-cleaned growth would reach 10000 entries; the window keeps at
	// most window+1 live entries, so allow a small constant multiple.
	limit := 3*(window+1) + 1
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 10000; i++ {
		_ = tr.Check(nextTestSeq(rng, tr.maxSeen, tr.windowSize))
		if n := len(tr.seen); n > limit {
			t.Fatalf("step %d: seen holds %d entries, want <= %d", i, n, limit)
		}
	}
	start := tr.maxSeen + 1
	for seq := start; seq < start+10000; seq++ {
		if err := tr.Check(seq); err != nil {
			t.Fatalf("Check(%d): %v", seq, err)
		}
		if n := len(tr.seen); n > limit {
			t.Fatalf("in-order seq %d: seen holds %d entries, want <= %d", seq, n, limit)
		}
	}
}

func BenchmarkTrackerSequential(b *testing.B) {
	tr := NewTracker(0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := tr.Check(uint64(i) + 1); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkTrackerOutOfOrder feeds blocks of 8 sequence numbers in reverse
// order, so one Check in eight sets a new maximum and the rest are
// out-of-order lookups inside the window.
func BenchmarkTrackerOutOfOrder(b *testing.B) {
	tr := NewTracker(0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		block := uint64(i / 8)
		seq := block*8 + 8 - uint64(i%8)
		if err := tr.Check(seq); err != nil {
			b.Fatal(err)
		}
	}
}
