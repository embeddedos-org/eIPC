// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"cmp"
	"slices"
	"sync"
)

// HandlerFunc processes an incoming EIPC message and optionally returns a response.
type HandlerFunc func(msg Message) (*Message, error)

// Router dispatches incoming messages to registered handlers by message type.
// It supports priority-lane awareness: P0 messages are dispatched first.
type Router struct {
	mu       sync.RWMutex
	handlers map[MessageType]HandlerFunc
}

// NewRouter creates a new message router.
func NewRouter() *Router {
	return &Router{
		handlers: make(map[MessageType]HandlerFunc),
	}
}

// Handle registers a handler for the given message type.
func (r *Router) Handle(msgType MessageType, handler HandlerFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[msgType] = handler
}

// Dispatch routes a single message to its registered handler.
//
// Dispatch performs no identity check: any message reaches its handler.
// That is the unsecured/local path. Secured servers must use DispatchFor
// with the peer bound to the connection instead.
func (r *Router) Dispatch(msg Message) (*Message, error) {
	r.mu.RLock()
	handler, ok := r.handlers[msg.Type]
	r.mu.RUnlock()

	if !ok {
		return nil, nil
	}
	return handler(msg)
}

// DispatchFor validates msg against the authenticated peer before
// dispatching: a forged Source or SessionID, or an ungranted Capability,
// never reaches a handler. A nil peer behaves exactly like Dispatch
// (unsecured/local path).
func (r *Router) DispatchFor(msg Message, peer *AuthenticatedPeer) (*Message, error) {
	if err := peer.ValidateMessage(msg); err != nil {
		return nil, err
	}
	return r.Dispatch(msg)
}

// DispatchBatch processes a batch of messages in priority order (P0 first).
// Messages with the same priority are dispatched in the order they appear
// in the batch.
func (r *Router) DispatchBatch(messages []Message) []DispatchResult {
	return r.dispatchBatch(messages, r.Dispatch)
}

// DispatchBatchFor is DispatchBatch with per-message identity binding:
// each message is validated against the authenticated peer before its
// handler runs. A nil peer behaves exactly like DispatchBatch.
func (r *Router) DispatchBatchFor(messages []Message, peer *AuthenticatedPeer) []DispatchResult {
	return r.dispatchBatch(messages, func(msg Message) (*Message, error) {
		return r.DispatchFor(msg, peer)
	})
}

func (r *Router) dispatchBatch(messages []Message, dispatch func(Message) (*Message, error)) []DispatchResult {
	// Snapshot the batch (one allocation for all messages) so what is
	// dispatched does not change if a handler rewrites the caller's
	// slice, then order it by priority. The sort is stable, so messages
	// in the same priority lane keep their batch order.
	items := make([]priorityItem, len(messages))
	for i, msg := range messages {
		items[i] = priorityItem{msg: msg, index: i}
	}
	slices.SortStableFunc(items, func(a, b priorityItem) int {
		return cmp.Compare(a.msg.Priority, b.msg.Priority)
	})

	results := make([]DispatchResult, len(messages))
	for i := range items {
		resp, err := dispatch(items[i].msg)
		results[items[i].index] = DispatchResult{Response: resp, Err: err}
	}
	return results
}

// DispatchResult holds the outcome of dispatching a single message.
type DispatchResult struct {
	Response *Message
	Err      error
}

// priorityItem is a batch message and its position in the batch.
type priorityItem struct {
	msg   Message
	index int
}
