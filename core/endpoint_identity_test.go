// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package core

import (
	"errors"
	"testing"

	"github.com/embeddedos-org/eipc/protocol"
)

// TestServerEndpointBindPeer_AcceptsGenuineMessage proves a bound endpoint
// accepts a message whose Source and SessionID match the peer, including
// the client-side session stamping (ClientEndpoint stamps its session
// token when the message carries none).
func TestServerEndpointBindPeer_AcceptsGenuineMessage(t *testing.T) {
	clientConn, serverConn := setupTCPPair(t)
	defer clientConn.Close()
	defer serverConn.Close()

	hmacKey := []byte("test-secret-key-for-hmac-256bit!")
	c := protocol.DefaultCodec()

	clientEP := NewClientEndpoint(clientConn, c, hmacKey, "tok-abc123")
	serverEP := NewServerEndpoint(serverConn, c, hmacKey)
	serverEP.BindPeer(&AuthenticatedPeer{
		ServiceID:    "ebot.client",
		SessionToken: "tok-abc123",
		Capabilities: []string{"ai:chat"},
	})

	msgCh := make(chan Message, 1)
	errCh := make(chan error, 1)
	go func() {
		received, err := serverEP.Receive()
		if err != nil {
			errCh <- err
			return
		}
		msgCh <- received
	}()

	// No SessionID set on the message: the client endpoint stamps it.
	msg := NewMessage(TypeChat, "ebot.client", []byte(`{"prompt":"hi"}`))
	if err := clientEP.Send(msg); err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	select {
	case received := <-msgCh:
		if received.Source != "ebot.client" {
			t.Errorf("source mismatch: got %q", received.Source)
		}
		if received.SessionID != "tok-abc123" {
			t.Errorf("session was not stamped/bound: got %q", received.SessionID)
		}
	case err := <-errCh:
		t.Fatalf("Receive rejected a genuine message: %v", err)
	}
}

// TestServerEndpointBindPeer_RejectsForgedSource proves a bound endpoint
// drops a message that claims another service's identity, even when the
// session token is correct.
func TestServerEndpointBindPeer_RejectsForgedSource(t *testing.T) {
	clientConn, serverConn := setupTCPPair(t)
	defer clientConn.Close()
	defer serverConn.Close()

	hmacKey := []byte("test-secret-key-for-hmac-256bit!")
	c := protocol.DefaultCodec()

	clientEP := NewClientEndpoint(clientConn, c, hmacKey, "tok-abc123")
	serverEP := NewServerEndpoint(serverConn, c, hmacKey)
	serverEP.BindPeer(&AuthenticatedPeer{
		ServiceID:    "ebot.client",
		SessionToken: "tok-abc123",
	})

	errCh := make(chan error, 1)
	go func() {
		_, err := serverEP.Receive()
		errCh <- err
	}()

	msg := NewMessage(TypeChat, "eipc-server", []byte(`{}`))
	msg.SessionID = "tok-abc123"
	if err := clientEP.Send(msg); err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	if err := <-errCh; !errors.Is(err, ErrAuth) {
		t.Fatalf("expected ErrAuth for forged source, got %v", err)
	}
}

// TestServerEndpointBindPeer_RejectsWrongSession proves a bound endpoint
// drops a message from the right service carrying another session's token.
func TestServerEndpointBindPeer_RejectsWrongSession(t *testing.T) {
	clientConn, serverConn := setupTCPPair(t)
	defer clientConn.Close()
	defer serverConn.Close()

	hmacKey := []byte("test-secret-key-for-hmac-256bit!")
	c := protocol.DefaultCodec()

	clientEP := NewClientEndpoint(clientConn, c, hmacKey, "tok-other-session")
	serverEP := NewServerEndpoint(serverConn, c, hmacKey)
	serverEP.BindPeer(&AuthenticatedPeer{
		ServiceID:    "ebot.client",
		SessionToken: "tok-abc123",
	})

	errCh := make(chan error, 1)
	go func() {
		_, err := serverEP.Receive()
		errCh <- err
	}()

	msg := NewMessage(TypeChat, "ebot.client", []byte(`{}`))
	msg.SessionID = "tok-other-session"
	if err := clientEP.Send(msg); err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	if err := <-errCh; !errors.Is(err, ErrAuth) {
		t.Fatalf("expected ErrAuth for wrong session, got %v", err)
	}
}

// TestServerEndpointBindPeer_ClearsOnNil proves BindPeer(nil) removes the
// binding and restores the previous unbound behavior.
func TestServerEndpointBindPeer_ClearsOnNil(t *testing.T) {
	clientConn, serverConn := setupTCPPair(t)
	defer clientConn.Close()
	defer serverConn.Close()

	hmacKey := []byte("test-secret-key-for-hmac-256bit!")
	c := protocol.DefaultCodec()

	serverEP := NewServerEndpoint(serverConn, c, hmacKey)
	serverEP.BindPeer(&AuthenticatedPeer{ServiceID: "ebot.client", SessionToken: "tok-abc123"})
	if serverEP.BoundPeer() == nil {
		t.Fatal("expected a bound peer")
	}
	serverEP.BindPeer(nil)
	if serverEP.BoundPeer() != nil {
		t.Fatal("expected the binding to be cleared")
	}

	msgCh := make(chan Message, 1)
	errCh := make(chan error, 1)
	go func() {
		received, err := serverEP.Receive()
		if err != nil {
			errCh <- err
			return
		}
		msgCh <- received
	}()

	clientEP := NewClientEndpoint(clientConn, c, hmacKey, "tok-abc123")
	msg := NewMessage(TypeChat, "anyone", []byte(`{}`))
	if err := clientEP.Send(msg); err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	select {
	case <-msgCh:
	case err := <-errCh:
		t.Fatalf("unbound endpoint rejected a message: %v", err)
	}
}

// TestServerEndpointReceive_IdentityErrors pins the exact result of the
// identity check in Receive for every branch of ValidateIdentity, for a
// bound and an unbound endpoint, including the error text a caller logs.
func TestServerEndpointReceive_IdentityErrors(t *testing.T) {
	peer := &AuthenticatedPeer{
		ServiceID:    "ebot.client",
		SessionToken: "tok-abc123",
		Capabilities: []string{"ai:chat"},
	}
	tests := []struct {
		name    string
		bind    *AuthenticatedPeer
		source  string
		session string
		wantErr string
	}{
		{"bound genuine", peer, "ebot.client", "tok-abc123", ""},
		{"bound no source", peer, "", "tok-abc123", "eipc: authentication failed: message has no source"},
		{"bound forged source", peer, "eni.min", "tok-abc123", `eipc: authentication failed: source "eni.min" is not the authenticated peer "ebot.client"`},
		{"bound no session", peer, "ebot.client", "", `eipc: authentication failed: message from "ebot.client" carries no session`},
		{"bound wrong session", peer, "ebot.client", "tok-other", `eipc: authentication failed: session mismatch for "ebot.client"`},
		{"unbound", nil, "", "", ""},
	}

	hmacKey := []byte("test-secret-key-for-hmac-256bit!")
	c := protocol.DefaultCodec()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			capture := &captureConn{}
			client := NewClientEndpoint(capture, c, hmacKey, "")
			msg := NewMessage(TypeChat, tt.source, []byte(`{}`))
			msg.SessionID = tt.session
			if err := client.Send(msg); err != nil {
				t.Fatalf("Send failed: %v", err)
			}

			server := NewServerEndpoint(&benchConn{frames: capture.sent}, c, hmacKey)
			server.BindPeer(tt.bind)
			got, err := server.Receive()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Receive: unexpected error %v", err)
				}
				if got.Source != tt.source || got.SessionID != tt.session {
					t.Fatalf("Receive returned %q/%q, want %q/%q", got.Source, got.SessionID, tt.source, tt.session)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("Receive error = %v, want %q", err, tt.wantErr)
			}
			if !errors.Is(err, ErrAuth) {
				t.Fatalf("Receive error %v does not wrap ErrAuth", err)
			}
			if got.Source != "" || got.Payload != nil {
				t.Fatalf("Receive returned a non-zero message with an error: %+v", got)
			}
		})
	}
}
