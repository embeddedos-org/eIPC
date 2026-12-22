// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"hash"
	"sync"
)

// macPool hands out HMAC-SHA256 states keyed with one endpoint's key.
// hmac.New derives and hashes the inner and outer key blocks and makes
// several allocations; a pooled state skips that work and is rewound
// with Reset instead. Send and Receive may run concurrently without a
// lock, so each call takes its own state from the pool and returns it
// when done: a state is never used by two goroutines at once.
type macPool struct {
	pool sync.Pool
}

// newMACPool returns a pool of states keyed with a copy of key, taken
// now, so later changes to the caller's slice do not reach the pool.
func newMACPool(key []byte) *macPool {
	key = bytes.Clone(key)
	p := &macPool{}
	p.pool.New = func() any { return hmac.New(sha256.New, key) }
	return p
}

// sum appends the HMAC-SHA256 of the concatenation of parts to dst.
// The state is reset before it goes back to the pool so it does not keep
// buffered message bytes.
func (p *macPool) sum(dst []byte, parts ...[]byte) []byte {
	h := p.pool.Get().(hash.Hash)
	for _, part := range parts {
		h.Write(part)
	}
	dst = h.Sum(dst)
	h.Reset()
	p.pool.Put(h)
	return dst
}

// sign returns the HMAC-SHA256 of the concatenation of parts in a new
// slice owned by the caller; it equals integrity.Sign over the joined
// parts.
func (p *macPool) sign(parts ...[]byte) []byte {
	return p.sum(make([]byte, 0, sha256.Size), parts...)
}

// verify reports, comparing in constant time with hmac.Equal, whether mac
// is the HMAC-SHA256 of the concatenation of parts; it equals
// integrity.Verify over the joined parts.
func (p *macPool) verify(mac []byte, parts ...[]byte) bool {
	var expected [sha256.Size]byte
	return hmac.Equal(p.sum(expected[:0], parts...), mac)
}
