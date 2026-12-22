// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package protocol

import (
	"strconv"
	"testing"
)

func retentionDescriptor(name string, offset uint64) TensorDescriptor {
	return TensorDescriptor{
		Dtype:        TensorF32,
		Shape:        []int64{16},
		Strides:      []int64{1},
		ShmName:      name,
		Offset:       offset,
		Size:         64,
		Capabilities: []string{"inference.local"},
	}
}

// Deregistering the last span of a segment must drop the segment's
// map entry, so churn across many unique segment names does not grow
// the registry.
func TestTensorRegistryDeregisterDropsEmptySegments(t *testing.T) {
	r := NewTensorRegistry()
	const n = 1000
	for i := 0; i < n; i++ {
		name := "seg-" + strconv.Itoa(i)
		if err := r.Register(retentionDescriptor(name, 0)); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
		if !r.Deregister(name, 0) {
			t.Fatalf("deregister %s = false", name)
		}
	}
	if got := len(r.spans); got != 0 {
		t.Fatalf("len(spans) after %d register/deregister pairs = %d, want 0", n, got)
	}
	// An emptied segment behaves like one never seen.
	if got := r.Spans("seg-0"); got == nil || len(got) != 0 {
		t.Fatalf("Spans(seg-0) = %#v, want empty non-nil", got)
	}
	if r.Deregister("seg-0", 0) {
		t.Fatal("deregister in emptied segment = true, want false")
	}
	if err := r.Register(retentionDescriptor("seg-0", 0)); err != nil {
		t.Fatalf("re-register in emptied segment: %v", err)
	}
}

// Deregister must not leave the removed span, with its Shape,
// Strides and Capabilities slices, reachable in the backing array
// past the live length.
func TestTensorRegistryDeregisterClearsTail(t *testing.T) {
	r := NewTensorRegistry()
	for _, off := range []uint64{0, 64, 128} {
		if err := r.Register(retentionDescriptor("seg", off)); err != nil {
			t.Fatalf("register %d: %v", off, err)
		}
	}
	if !r.Deregister("seg", 64) {
		t.Fatal("deregister = false")
	}
	live := r.spans["seg"]
	if len(live) != 2 || live[0].offset != 0 || live[1].offset != 128 {
		t.Fatalf("live spans = %+v, want offsets [0 128]", live)
	}
	for i, s := range live[len(live):cap(live)] {
		if s.desc.Shape != nil || s.desc.Strides != nil || s.desc.Capabilities != nil || s.desc.ShmName != "" {
			t.Fatalf("backing array tail[%d] still holds %+v", i, s.desc)
		}
	}
}

// BenchmarkTensorRegistryChurn registers and deregisters one span in
// a fresh segment name per iteration, the pattern of short-lived
// per-request segments. The segments metric is the number of map
// entries left at the end.
func BenchmarkTensorRegistryChurn(b *testing.B) {
	r := NewTensorRegistry()
	d := retentionDescriptor("", 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.ShmName = "seg-" + strconv.Itoa(i)
		if err := r.Register(d); err != nil {
			b.Fatal(err)
		}
		if !r.Deregister(d.ShmName, 0) {
			b.Fatal("deregister = false")
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(len(r.spans)), "segments")
}

// BenchmarkTensorRegistryChurnSameSegment registers and deregisters
// one span in a single segment, which empties and refills it on every
// iteration.
func BenchmarkTensorRegistryChurnSameSegment(b *testing.B) {
	r := NewTensorRegistry()
	d := retentionDescriptor("seg", 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.Register(d); err != nil {
			b.Fatal(err)
		}
		if !r.Deregister(d.ShmName, 0) {
			b.Fatal("deregister = false")
		}
	}
}
