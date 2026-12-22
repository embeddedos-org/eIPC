// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package protocol

import (
	"fmt"
	"slices"
	"sort"
	"sync"
)

// TensorRegistry tracks the live tensor spans of a session, keyed by
// shm segment name. It is the registration-side check the eNI
// security audit's phase 2 (finding F2-1) calls for: a single
// TensorDescriptor can be validated in isolation by Validate(), but
// overlap is a *session* property — only a registry that sees every
// span in a segment can refuse two live descriptors claiming the
// same bytes.
//
// The registry owns no memory and maps nothing; it is bookkeeping
// for the session layer that hands descriptors to consumers, so a
// descriptor that was never registered (or was deregistered) is
// not a live span, and a span that is still registered cannot be
// handed out twice.
type TensorRegistry struct {
	mu    sync.Mutex
	spans map[string][]registeredSpan // per segment, in registration order
	// index holds the same spans per segment, sorted by offset, so
	// Register finds an overlap by binary search instead of scanning
	// every live span. Live spans are disjoint, so the index is
	// sorted by end as well. Entries are small, which keeps the
	// sorted insert cheap.
	index map[string][]spanKey
	seq   uint64 // registration counter, orders index entries by age
}

type registeredSpan struct {
	offset uint64
	size   uint64
	desc   TensorDescriptor
}

type spanKey struct {
	offset uint64
	size   uint64
	seq    uint64
}

// NewTensorRegistry returns an empty registry.
func NewTensorRegistry() *TensorRegistry {
	return &TensorRegistry{
		spans: make(map[string][]registeredSpan),
		index: make(map[string][]spanKey),
	}
}

// Register validates d and records its span as live in its segment.
//
// A descriptor that fails Validate never enters the registry. A
// zero-size descriptor is refused outright: it claims no bytes, so
// registering it could only mask a bookkeeping bug. Within one
// segment (one ShmName), the half-open span [Offset, Offset+Size)
// must not intersect any live span; adjacency (end == start) is
// allowed. Spans in different segments are independent and never
// conflict. Validate() has already established that Offset+Size
// does not wrap, so the intersection test cannot overflow.
func (r *TensorRegistry) Register(d TensorDescriptor) error {
	if err := d.Validate(); err != nil {
		return err
	}
	if d.Size == 0 {
		return fmt.Errorf("%w: zero-size span", ErrTensorDims)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	idx := r.index[d.ShmName]
	end := d.Offset + d.Size
	// idx[i] is the first live span ending after d starts. The spans
	// intersecting d are the run idx[i:j] that also start before d
	// ends; when it is empty, inserting d at i keeps idx sorted.
	i := sort.Search(len(idx), func(k int) bool { return idx[k].offset+idx[k].size > d.Offset })
	j := i
	for j < len(idx) && idx[j].offset < end {
		j++
	}
	if j > i {
		// Report the earliest-registered intersecting span, as a
		// scan in registration order would.
		first := idx[i]
		for _, s := range idx[i+1 : j] {
			if s.seq < first.seq {
				first = s
			}
		}
		return fmt.Errorf("%w: [%d, %d) intersects live span [%d, %d) in segment %q",
			ErrTensorOverlap, d.Offset, end, first.offset, first.offset+first.size, d.ShmName)
	}
	r.seq++
	r.index[d.ShmName] = slices.Insert(idx, i, spanKey{offset: d.Offset, size: d.Size, seq: r.seq})
	r.spans[d.ShmName] = append(r.spans[d.ShmName], registeredSpan{offset: d.Offset, size: d.Size, desc: d})
	return nil
}

// Deregister removes the live span starting at offset in the named
// segment, reporting whether such a span existed. Removing a span
// frees its bytes for a later Register.
func (r *TensorRegistry) Deregister(shmName string, offset uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	live := r.spans[shmName]
	for i, s := range live {
		if s.offset == offset {
			r.spans[shmName] = append(live[:i], live[i+1:]...)
			idx := r.index[shmName]
			k := sort.Search(len(idx), func(k int) bool { return idx[k].offset >= offset })
			r.index[shmName] = slices.Delete(idx, k, k+1)
			return true
		}
	}
	return false
}

// Spans returns the live descriptors registered in the named
// segment, sorted by offset. The result is a copy; mutating it
// does not affect the registry.
func (r *TensorRegistry) Spans(shmName string) []TensorDescriptor {
	r.mu.Lock()
	defer r.mu.Unlock()

	live := r.spans[shmName]
	out := make([]TensorDescriptor, len(live))
	for i, s := range live {
		out[i] = s.desc
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Offset < out[j].Offset })
	return out
}
