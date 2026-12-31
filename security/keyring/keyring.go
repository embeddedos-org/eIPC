// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package keyring

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type KeyEntry struct {
	ID        string
	Key       []byte
	CreatedAt time.Time
	ExpiresAt time.Time
	Revoked   bool
}

type Keyring struct {
	mu   sync.RWMutex
	keys map[string]*KeyEntry
}

func New() *Keyring {
	return &Keyring{keys: make(map[string]*KeyEntry)}
}

func (kr *Keyring) Generate(id string, keyLen int, ttl time.Duration) (*KeyEntry, error) {
	if id == "" {
		return nil, fmt.Errorf("key id is required")
	}
	if keyLen <= 0 {
		keyLen = 32
	}
	raw := make([]byte, keyLen)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("generate random key: %w", err)
	}
	now := time.Now().UTC()
	entry := &KeyEntry{ID: id, Key: raw, CreatedAt: now}
	if ttl > 0 {
		entry.ExpiresAt = now.Add(ttl)
	}
	kr.mu.Lock()
	defer kr.mu.Unlock()
	kr.keys[id] = entry
	return entry.clone(), nil
}

func (kr *Keyring) Store(id string, key []byte, ttl time.Duration) error {
	if id == "" || len(key) == 0 {
		return fmt.Errorf("id and key are required")
	}
	now := time.Now().UTC()
	entry := &KeyEntry{ID: id, Key: make([]byte, len(key)), CreatedAt: now}
	copy(entry.Key, key)
	if ttl > 0 {
		entry.ExpiresAt = now.Add(ttl)
	}
	kr.mu.Lock()
	defer kr.mu.Unlock()
	kr.keys[id] = entry
	return nil
}

func (kr *Keyring) Lookup(id string) (*KeyEntry, error) {
	kr.mu.RLock()
	defer kr.mu.RUnlock()
	entry, ok := kr.keys[id]
	if !ok {
		return nil, fmt.Errorf("key %q not found", id)
	}
	if entry.Revoked {
		return nil, fmt.Errorf("key %q has been revoked", id)
	}
	if !entry.ExpiresAt.IsZero() && time.Now().After(entry.ExpiresAt) {
		return nil, fmt.Errorf("key %q has expired", id)
	}
	return entry.clone(), nil
}

func (kr *Keyring) Revoke(id string) error {
	kr.mu.Lock()
	defer kr.mu.Unlock()
	entry, ok := kr.keys[id]
	if !ok {
		return fmt.Errorf("key %q not found", id)
	}
	entry.Revoked = true
	return nil
}

func (kr *Keyring) Delete(id string) {
	kr.mu.Lock()
	defer kr.mu.Unlock()
	delete(kr.keys, id)
}

func (kr *Keyring) Rotate(id string, keyLen int, ttl time.Duration) (*KeyEntry, error) {
	suffix, err := randomBytes(4)
	if err != nil {
		return nil, fmt.Errorf("rotate %q: %w", id, err)
	}
	oldID := id + ".prev." + hex.EncodeToString(suffix)
	kr.mu.Lock()
	if old, ok := kr.keys[id]; ok {
		old.Revoked = true
		kr.keys[oldID] = old
		delete(kr.keys, id)
	}

	if keyLen <= 0 {
		keyLen = 32
	}
	raw := make([]byte, keyLen)
	if _, err := rand.Read(raw); err != nil {
		kr.mu.Unlock()
		return nil, fmt.Errorf("generate random key: %w", err)
	}
	now := time.Now().UTC()
	entry := &KeyEntry{ID: id, Key: raw, CreatedAt: now}
	if ttl > 0 {
		entry.ExpiresAt = now.Add(ttl)
	}
	kr.keys[id] = entry
	kr.mu.Unlock()
	return entry.clone(), nil
}

// clone returns a copy of e with its own Key slice. Store already copies
// the caller's key on the way in; the entries handed back out are copied
// too, so a caller cannot change the stored key material and reading a
// returned entry does not race with Revoke or Rotate updating the stored one.
func (e *KeyEntry) clone() *KeyEntry {
	c := *e
	c.Key = append([]byte(nil), e.Key...)
	return &c
}

func (kr *Keyring) ListActive() []KeyEntry {
	kr.mu.RLock()
	defer kr.mu.RUnlock()
	now := time.Now()
	var result []KeyEntry
	for _, e := range kr.keys {
		if e.Revoked {
			continue
		}
		if !e.ExpiresAt.IsZero() && now.After(e.ExpiresAt) {
			continue
		}
		result = append(result, *e)
	}
	return result
}

func (kr *Keyring) Cleanup() int {
	kr.mu.Lock()
	defer kr.mu.Unlock()
	now := time.Now()
	removed := 0
	for id, e := range kr.keys {
		if e.Revoked || (!e.ExpiresAt.IsZero() && now.After(e.ExpiresAt)) {
			delete(kr.keys, id)
			removed++
		}
	}
	return removed
}

// randomBytes returns n cryptographically random bytes.
//
// The error is returned rather than discarded: the previous form assigned
// rand.Read's two results to one variable, which did not compile, and
// discarding the error would have let a CSPRNG failure yield an all-zero
// buffer with no indication.
func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("read %d random bytes: %w", n, err)
	}
	return b, nil
}
