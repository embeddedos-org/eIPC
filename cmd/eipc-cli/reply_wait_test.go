// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/embeddedos-org/eipc/core"
	"github.com/embeddedos-org/eipc/protocol"
	"github.com/embeddedos-org/eipc/transport/tcp"
)

// runMainArg is the first argument a test passes to its own binary to ask
// for the CLI's main() instead of the test runner. Dispatch is on argv, not
// the environment, so an inherited variable cannot turn a normal `go test`
// run into a CLI run.
const runMainArg = "-eipc-cli-test-run-main"

// TestMain lets a test run the CLI's main() in a child process: the commands
// end with os.Exit and log.Fatalf, which would end the test binary.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == runMainArg {
		// Drop the marker so main() sees the command as os.Args[1].
		os.Args = append(os.Args[:1], os.Args[2:]...)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// wantDefaultWait is the wait send and ping must use without --timeout. It
// is written out here, not taken from main.go, so that a changed default
// shows up as a failed test.
const wantDefaultWait = 5 * time.Second

// stopAfter is how long a test lets the CLI run before it stops it. It is
// well above wantDefaultWait, so only a command that waits without a limit
// reaches it.
const stopAfter = 25 * time.Second

// cliResult is what one run of the CLI left behind.
type cliResult struct {
	out      string        // stdout and stderr together
	exitCode int           // -1 when the test had to stop the command
	stopped  bool          // true when the command was still running at stopAfter
	elapsed  time.Duration // how long the command ran
}

// testKey returns a fresh HMAC key; no key material is committed.
func testKey(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("make test key: %v", err)
	}
	return hex.EncodeToString(b)
}

// runCLI runs the CLI's main() with args in a child process.
func runCLI(t *testing.T, key string, args ...string) cliResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), stopAfter)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], append([]string{runMainArg}, args...)...)
	cmd.Env = append(os.Environ(),
		"EIPC_HMAC_KEY="+key,
		"EIPC_KEY_FILE=",
	)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	res := cliResult{out: string(out), elapsed: time.Since(start)}
	t.Logf("eipc-cli %s\n%s(ran %v)", strings.Join(args, " "), out, res.elapsed.Round(100*time.Millisecond))

	if ctx.Err() != nil {
		res.stopped = true
		res.exitCode = -1
		return res
	}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		res.exitCode = 0
	case errors.As(err, &exitErr):
		res.exitCode = exitErr.ExitCode()
	default:
		t.Fatalf("run eipc-cli: %v", err)
	}
	return res
}

// quietPeer listens on a local port, accepts every connection, reads what
// arrives and never writes. With closeAfterRead it closes each connection
// once one whole frame has arrived; otherwise it keeps them open until the
// test ends.
func quietPeer(t *testing.T, closeAfterRead bool) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	var mu sync.Mutex
	var conns []net.Conn
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
	})

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
			go func() {
				if closeAfterRead {
					// The CLI writes the 4-byte length and the frame in two
					// writes; closing before both are read could reset the
					// connection under the second write.
					var n [4]byte
					if _, err := io.ReadFull(c, n[:]); err == nil {
						_, _ = io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint32(n[:])))
					}
					c.Close()
					return
				}
				_, _ = io.Copy(io.Discard, c)
			}()
		}
	}()
	return ln.Addr().String()
}

// replyingPeer is an EIPC endpoint that answers the first message of each
// connection with an ack, as the hello-eipc example server does.
func replyingPeer(t *testing.T, key string) string {
	t.Helper()
	srv := tcp.New()
	if err := srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { srv.Close() })

	go func() {
		for {
			conn, err := srv.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				ep := core.NewServerEndpoint(conn, protocol.DefaultCodec(), []byte(key))
				msg, err := ep.Receive()
				if err != nil {
					return
				}
				_ = ep.Send(core.Message{
					Version:   core.ProtocolVersion,
					Type:      core.TypeAck,
					Source:    "test-peer",
					Timestamp: time.Now().UTC(),
					RequestID: msg.RequestID,
					Payload:   []byte(`{"status":"ok"}`),
				})
			}()
		}
	}()
	return srv.Addr()
}

// A peer that accepts the connection and never answers must not keep ping
// waiting: it gives up after the default wait and reports a failure.
func TestPingGivesUpOnSilentPeer(t *testing.T) {
	t.Parallel()
	addr := quietPeer(t, false)

	res := runCLI(t, testKey(t), "ping", "--addr", addr)

	if res.stopped {
		t.Fatalf("ping was still waiting after %v and had to be stopped", stopAfter)
	}
	if res.exitCode != 1 {
		t.Errorf("exit status = %d, want 1 for a ping that got no answer", res.exitCode)
	}
	if want := "no response within " + wantDefaultWait.String(); !strings.Contains(res.out, want) {
		t.Errorf("output does not say %q", want)
	}
	if res.elapsed < wantDefaultWait {
		t.Errorf("ping ended after %v, before the default wait of %v", res.elapsed, wantDefaultWait)
	}
}

// send prints "no response (connection closed or timeout)"; the timeout has
// to exist for a peer that stays silent.
func TestSendGivesUpOnSilentPeer(t *testing.T) {
	t.Parallel()
	addr := quietPeer(t, false)

	res := runCLI(t, testKey(t), "send", "--addr", addr, "--type", "chat", "--payload", `{"text":"hello"}`)

	if res.stopped {
		t.Fatalf("send was still waiting after %v and had to be stopped", stopAfter)
	}
	// The message itself went out, so a missing reply is not an error.
	if res.exitCode != 0 {
		t.Errorf("exit status = %d, want 0", res.exitCode)
	}
	for _, want := range []string{"sent type=chat", "no response (connection closed or timeout)"} {
		if !strings.Contains(res.out, want) {
			t.Errorf("output does not say %q", want)
		}
	}
	if res.elapsed < wantDefaultWait {
		t.Errorf("send ended after %v, before the default wait of %v", res.elapsed, wantDefaultWait)
	}
}

// --timeout sets the wait for both commands.
func TestTimeoutFlagSetsTheWait(t *testing.T) {
	t.Parallel()
	addr := quietPeer(t, false)
	key := testKey(t)

	ping := runCLI(t, key, "ping", "--addr", addr, "--timeout", "300ms")
	if ping.stopped {
		t.Fatalf("ping --timeout 300ms was still waiting after %v", stopAfter)
	}
	if ping.exitCode != 1 {
		t.Errorf("ping: exit status = %d, want 1", ping.exitCode)
	}
	if want := "no response within 300ms"; !strings.Contains(ping.out, want) {
		t.Errorf("ping: output does not say %q", want)
	}
	if ping.elapsed >= wantDefaultWait {
		t.Errorf("ping --timeout 300ms ran %v, as long as the default wait", ping.elapsed)
	}

	send := runCLI(t, key, "send", "--addr", addr, "--timeout", "300ms")
	if send.stopped {
		t.Fatalf("send --timeout 300ms was still waiting after %v", stopAfter)
	}
	if send.exitCode != 0 {
		t.Errorf("send: exit status = %d, want 0", send.exitCode)
	}
	if want := "no response (connection closed or timeout)"; !strings.Contains(send.out, want) {
		t.Errorf("send: output does not say %q", want)
	}
	if send.elapsed >= wantDefaultWait {
		t.Errorf("send --timeout 300ms ran %v, as long as the default wait", send.elapsed)
	}
}

// A wait of zero or less is refused before anything is sent.
func TestTimeoutMustBeGreaterThanZero(t *testing.T) {
	t.Parallel()
	addr := quietPeer(t, false)
	key := testKey(t)

	for _, command := range []string{"ping", "send"} {
		for _, value := range []string{"0", "0s", "-1s"} {
			res := runCLI(t, key, command, "--addr", addr, "--timeout", value)
			if res.stopped {
				t.Fatalf("%s --timeout %s was still running after %v", command, value, stopAfter)
			}
			if res.exitCode != 2 {
				t.Errorf("%s --timeout %s: exit status = %d, want 2", command, value, res.exitCode)
			}
			if want := "--timeout must be greater than zero"; !strings.Contains(res.out, want) {
				t.Errorf("%s --timeout %s: output does not say %q", command, value, want)
			}
			if strings.Contains(res.out, "sent type=") || strings.Contains(res.out, "no response") {
				t.Errorf("%s --timeout %s went on to talk to the peer", command, value)
			}
		}
	}
}

// When the peer drops the connection without an answer, ping has failed and
// must say so in its exit status.
func TestPingFailsWhenPeerCloses(t *testing.T) {
	t.Parallel()
	addr := quietPeer(t, true)

	res := runCLI(t, testKey(t), "ping", "--addr", addr)

	if res.stopped {
		t.Fatalf("ping was still waiting after %v and had to be stopped", stopAfter)
	}
	if res.exitCode != 1 {
		t.Errorf("exit status = %d, want 1 for a ping that got no answer", res.exitCode)
	}
	if want := "no response ("; !strings.Contains(res.out, want) {
		t.Errorf("output does not say %q", want)
	}
}

// A peer that answers: ping reports the round trip and exits 0.
func TestPingReportsReply(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	addr := replyingPeer(t, key)

	res := runCLI(t, key, "ping", "--addr", addr)

	if res.stopped {
		t.Fatalf("ping was still waiting after %v and had to be stopped", stopAfter)
	}
	if res.exitCode != 0 {
		t.Errorf("exit status = %d, want 0", res.exitCode)
	}
	if want := "ping " + addr + ": rtt="; !strings.Contains(res.out, want) {
		t.Errorf("output does not say %q", want)
	}
}

// A peer that answers: send prints the reply and exits 0.
func TestSendPrintsReply(t *testing.T) {
	t.Parallel()
	key := testKey(t)
	addr := replyingPeer(t, key)

	res := runCLI(t, key, "send", "--addr", addr, "--type", "chat", "--payload", `{"text":"hello"}`)

	if res.stopped {
		t.Fatalf("send was still waiting after %v and had to be stopped", stopAfter)
	}
	if res.exitCode != 0 {
		t.Errorf("exit status = %d, want 0", res.exitCode)
	}
	for _, want := range []string{"sent type=chat", "[response] type=ack source=test-peer"} {
		if !strings.Contains(res.out, want) {
			t.Errorf("output does not say %q", want)
		}
	}
}
