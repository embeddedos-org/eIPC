// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/embeddedos-org/eipc/protocol"
	"github.com/embeddedos-org/eipc/security/integrity"
	"github.com/embeddedos-org/eipc/security/replay"
	"github.com/embeddedos-org/eipc/transport"
)

// Endpoint is the Go API surface for sending/receiving EIPC messages.
type Endpoint interface {
	Send(msg Message) error
	Receive() (Message, error)
	Close() error
}

// ClientEndpoint connects to an EIPC server and exchanges messages.
type ClientEndpoint struct {
	conn      transport.Connection
	codec     protocol.Codec
	hmacKey   []byte
	sessionID string
	sequence  atomic.Uint64
}

// NewClientEndpoint creates a client endpoint over an existing connection.
func NewClientEndpoint(conn transport.Connection, codec protocol.Codec, hmacKey []byte, sessionID string) *ClientEndpoint {
	return &ClientEndpoint{
		conn:      conn,
		codec:     codec,
		hmacKey:   hmacKey,
		sessionID: sessionID,
	}
}

func (e *ClientEndpoint) Send(msg Message) error {
	seq := e.sequence.Add(1)

	// Stamp the endpoint's session token when the message carries none,
	// so the server can bind the message to this authenticated session.
	// An explicitly set SessionID is left untouched.
	if msg.SessionID == "" {
		msg.SessionID = e.sessionID
	}

	hdr := protocol.Header{
		ServiceID:     msg.Source,
		SessionID:     msg.SessionID,
		RequestID:     msg.RequestID,
		Sequence:      seq,
		Timestamp:     msg.Timestamp.Format(time.RFC3339Nano),
		Priority:      uint8(msg.Priority),
		Capability:    msg.Capability,
		PayloadFormat: uint8(PayloadJSON),
	}
	hdrBytes, err := e.codec.Marshal(hdr)
	if err != nil {
		return fmt.Errorf("marshal header: %w", err)
	}

	frame := &protocol.Frame{
		Version: ProtocolVersion,
		MsgType: MsgTypeToByte(msg.Type),
		Flags:   protocol.FlagHMAC,
		Header:  hdrBytes,
		Payload: msg.Payload,
	}

	frame.MAC = integrity.Sign(e.hmacKey, frame.SignableBytes())

	return e.conn.Send(frame)
}

func (e *ClientEndpoint) Receive() (Message, error) {
	frame, err := e.conn.Receive()
	if err != nil {
		return Message{}, err
	}

	if err := verifyFrameIntegrity(e.hmacKey, frame); err != nil {
		return Message{}, err
	}

	var hdr protocol.Header
	if err := e.codec.Unmarshal(frame.Header, &hdr); err != nil {
		return Message{}, fmt.Errorf("unmarshal header: %w", err)
	}

	var ts time.Time
	if t, err := time.Parse(time.RFC3339Nano, hdr.Timestamp); err == nil {
		ts = t
	}

	return Message{
		Version:    frame.Version,
		Type:       msgTypeFromByte(frame.MsgType),
		Source:     hdr.ServiceID,
		Timestamp:  ts,
		SessionID:  hdr.SessionID,
		RequestID:  hdr.RequestID,
		Priority:   Priority(hdr.Priority),
		Capability: hdr.Capability,
		Payload:    frame.Payload,
	}, nil
}

func (e *ClientEndpoint) Close() error {
	return e.conn.Close()
}

// ServerEndpoint handles a single server-side connection.
type ServerEndpoint struct {
	conn             transport.Connection
	codec            protocol.Codec
	hmacKey          []byte
	replay           *replay.Tracker
	sendMu           sync.Mutex
	seq              atomic.Uint64
	peerCapabilities []string
	peerMu           sync.RWMutex
	peer             *AuthenticatedPeer
}

// SetPeerCapabilities sets the authenticated peer's capability list.
func (e *ServerEndpoint) SetPeerCapabilities(caps []string) {
	e.sendMu.Lock()
	defer e.sendMu.Unlock()
	cpy := make([]string, len(caps))
	copy(cpy, caps)
	e.peerCapabilities = cpy
}

// BindPeer binds the authenticated peer to this connection. Once bound,
// Receive rejects any message whose Source or SessionID does not match
// the peer, so a peer cannot impersonate another service on this
// connection. Binding also sets the peer's capabilities for
// ValidateCapability. Pass nil to clear the binding.
func (e *ServerEndpoint) BindPeer(peer *AuthenticatedPeer) {
	e.peerMu.Lock()
	if peer == nil {
		e.peer = nil
	} else {
		cpy := *peer
		caps := make([]string, len(peer.Capabilities))
		copy(caps, peer.Capabilities)
		cpy.Capabilities = caps
		e.peer = &cpy
	}
	e.peerMu.Unlock()
	e.SetPeerCapabilities(peerCapabilitiesOf(peer))
}

func peerCapabilitiesOf(peer *AuthenticatedPeer) []string {
	if peer == nil {
		return nil
	}
	return peer.Capabilities
}

// BoundPeer returns a copy of the peer bound to this connection, or nil
// when no peer is bound.
func (e *ServerEndpoint) BoundPeer() *AuthenticatedPeer {
	e.peerMu.RLock()
	defer e.peerMu.RUnlock()
	if e.peer == nil {
		return nil
	}
	cpy := *e.peer
	caps := make([]string, len(e.peer.Capabilities))
	copy(caps, e.peer.Capabilities)
	cpy.Capabilities = caps
	return &cpy
}

// validateBoundIdentity checks msg against the bound peer exactly like
// BoundPeer().ValidateIdentity(msg), without copying the peer and its
// capability list on every message. The bound peer is never mutated
// after BindPeer stores it (BindPeer replaces the pointer), and
// ValidateIdentity only reads ServiceID and SessionToken and keeps no
// reference to the peer, so validating it in place under the read lock
// is safe. A nil peer passes every message, as before.
func (e *ServerEndpoint) validateBoundIdentity(msg Message) error {
	e.peerMu.RLock()
	defer e.peerMu.RUnlock()
	return e.peer.ValidateIdentity(msg)
}

// ValidateCapability checks if msgCap is in the peer's granted capabilities.
func (e *ServerEndpoint) ValidateCapability(msgCap string) error {
	if msgCap == "" {
		return nil
	}
	e.sendMu.Lock()
	caps := e.peerCapabilities
	e.sendMu.Unlock()
	for _, c := range caps {
		if c == msgCap {
			return nil
		}
	}
	return fmt.Errorf("%w: peer lacks capability %q", ErrCapability, msgCap)
}

// verifyFrameIntegrity enforces fail-closed HMAC on secured endpoints.
// An endpoint configured with a key accepts only frames that carry a valid
// MAC: an unsigned frame is rejected with ErrIntegrity even though its
// sender omitted FlagHMAC. Previously verification was gated on the
// sender-controlled FlagHMAC, so an unsigned frame was accepted even by a
// keyed endpoint. Keyless endpoints (nil/empty key) keep today's behavior:
// flagged frames are still verified (against the empty key) and unsigned
// frames are accepted. Making keyless endpoints reject unsigned frames is
// a separate API decision, not part of this change.
func verifyFrameIntegrity(hmacKey []byte, frame *protocol.Frame) error {
	if len(hmacKey) > 0 && frame.Flags&protocol.FlagHMAC == 0 {
		return ErrIntegrity
	}
	if frame.Flags&protocol.FlagHMAC != 0 && !integrity.Verify(hmacKey, frame.SignableBytes(), frame.MAC) {
		return ErrIntegrity
	}
	return nil
}

// NewServerEndpoint wraps a server-side connection.
func NewServerEndpoint(conn transport.Connection, codec protocol.Codec, hmacKey []byte) *ServerEndpoint {
	return &ServerEndpoint{
		conn:    conn,
		codec:   codec,
		hmacKey: hmacKey,
		replay:  replay.NewTracker(0),
	}
}

func (e *ServerEndpoint) Send(msg Message) error {
	e.sendMu.Lock()
	defer e.sendMu.Unlock()

	seq := e.seq.Add(1)

	hdr := protocol.Header{
		ServiceID:     msg.Source,
		SessionID:     msg.SessionID,
		RequestID:     msg.RequestID,
		Sequence:      seq,
		Timestamp:     msg.Timestamp.Format(time.RFC3339Nano),
		Priority:      uint8(msg.Priority),
		Capability:    msg.Capability,
		PayloadFormat: uint8(PayloadJSON),
	}
	hdrBytes, err := e.codec.Marshal(hdr)
	if err != nil {
		return fmt.Errorf("marshal header: %w", err)
	}

	frame := &protocol.Frame{
		Version: ProtocolVersion,
		MsgType: MsgTypeToByte(msg.Type),
		Flags:   protocol.FlagHMAC,
		Header:  hdrBytes,
		Payload: msg.Payload,
	}

	frame.MAC = integrity.Sign(e.hmacKey, frame.SignableBytes())

	return e.conn.Send(frame)
}

func (e *ServerEndpoint) Receive() (Message, error) {
	frame, err := e.conn.Receive()
	if err != nil {
		return Message{}, err
	}

	if err := verifyFrameIntegrity(e.hmacKey, frame); err != nil {
		return Message{}, err
	}

	var hdr protocol.Header
	if err := e.codec.Unmarshal(frame.Header, &hdr); err != nil {
		return Message{}, fmt.Errorf("unmarshal header: %w", err)
	}

	if err := e.replay.Check(hdr.Sequence); err != nil {
		return Message{}, err
	}

	var ts time.Time
	if t, err := time.Parse(time.RFC3339Nano, hdr.Timestamp); err == nil {
		ts = t
	}

	msg := Message{
		Version:    frame.Version,
		Type:       msgTypeFromByte(frame.MsgType),
		Source:     hdr.ServiceID,
		Timestamp:  ts,
		SessionID:  hdr.SessionID,
		RequestID:  hdr.RequestID,
		Priority:   Priority(hdr.Priority),
		Capability: hdr.Capability,
		Payload:    frame.Payload,
	}

	// Identity binding (PR-EIPC-2): once a peer is bound to this
	// connection, only messages genuinely from that peer are accepted.
	// A forged Source or a session token from another session is
	// rejected here, before dispatch. Capability is deliberately not
	// checked here: the server loop enforces it with an error ack and
	// keeps the connection up, while an identity forgery drops it.
	// Unbound endpoints (e.g. during the auth handshake) are unaffected.
	if err := e.validateBoundIdentity(msg); err != nil {
		return Message{}, err
	}

	return msg, nil
}

func (e *ServerEndpoint) Close() error {
	return e.conn.Close()
}

// SetReadDeadline arms a read deadline on the underlying connection: the
// next Receive fails once the deadline passes. The server's post-auth
// loop re-arms it before every Receive, so an idle authenticated peer is
// dropped instead of holding its connection slot indefinitely.
func (e *ServerEndpoint) SetReadDeadline(deadline time.Time) error {
	return e.conn.SetReadDeadline(deadline)
}

// RemoteAddr returns the remote address of the underlying connection.
func (e *ServerEndpoint) RemoteAddr() string {
	return e.conn.RemoteAddr()
}

func msgTypeFromByte(b uint8) MessageType {
	switch b {
	case 'i':
		return TypeIntent
	case 'f':
		return TypeFeatures
	case 't':
		return TypeToolRequest
	case 'a':
		return TypeAck
	case 'A':
		return TypeAuth
	case 'H':
		return TypeChallenge
	case 'R':
		return TypeAuthResponse
	case 'p':
		return TypePolicyResult
	case 'h':
		return TypeHeartbeat
	case 'u':
		return TypeAudit
	case 'c':
		return TypeChat
	case 'C':
		return TypeComplete
	default:
		return MessageType(string(rune(b)))
	}
}

// MsgTypeToByte converts a MessageType to its wire byte representation.
func MsgTypeToByte(mt MessageType) uint8 {
	switch mt {
	case TypeIntent:
		return 'i'
	case TypeFeatures:
		return 'f'
	case TypeToolRequest:
		return 't'
	case TypeAck:
		return 'a'
	case TypeAuth:
		return 'A'
	case TypeChallenge:
		return 'H'
	case TypeAuthResponse:
		return 'R'
	case TypePolicyResult:
		return 'p'
	case TypeHeartbeat:
		return 'h'
	case TypeAudit:
		return 'u'
	case TypeChat:
		return 'c'
	case TypeComplete:
		return 'C'
	default:
		if len(mt) > 0 {
			return mt[0]
		}
		return 0
	}
}
