# eIPC: error handling

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Error model and codes

**Go.** Errors are Go `error` values. Sentinel values allow `errors.Is` checks; most call sites wrap them with `fmt.Errorf("...: %w", err)`.

| Sentinel | Meaning | Defined in |
| --- | --- | --- |
| `core.ErrAuth` | Authentication failed | [core/errors.go](../../core/errors.go) |
| `core.ErrCapability` | Capability check failed | [core/errors.go](../../core/errors.go) |
| `core.ErrIntegrity` | Frame MAC verification failed | [core/errors.go](../../core/errors.go) |
| `core.ErrReplay` | Replay detected (declared) | [core/errors.go](../../core/errors.go) |
| `core.ErrTimeout`, `core.ErrBackpressure` | Timeout, back-pressure limit (declared) | [core/errors.go](../../core/errors.go) |
| `protocol.ErrBadMagic`, `ErrBadVersion`, `ErrFrameTooLarge` | Frame decode and encode failures | [protocol/frame.go](../../protocol/frame.go) |
| `replay.ErrReplay` | Replayed, zero or too-old sequence number; this is the value `ServerEndpoint.Receive` returns | [security/replay/tracker.go](../../security/replay/tracker.go) |
| `encryption.ErrInvalidKeySize`, `ErrCiphertextTooShort` | AES-256-GCM helper input errors | [security/encryption/aes.go](../../security/encryption/aes.go) |

**C.** Every C API returns `eipc_status_t`: `EIPC_OK` and 16 `EIPC_ERR_*` values (no memory, invalid, I/O, timeout, auth, capability, integrity, replay, back-pressure, connect, protocol, frame too large, bad magic, bad version, not found, buffer) ([sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h)).

**On the wire.** A failed request is answered with an `ack` message whose payload has `status: "error"` and a free-text `error` ([core/events.go](../../core/events.go) `AckEvent`; [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)). There is no numeric or namespaced error code on the wire.

**Server behaviour by error class** ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go), [core/endpoint.go](../../core/endpoint.go)):

| Condition | Effect |
| --- | --- |
| Integrity, replay or bound-peer identity failure in `Receive` | `Receive` returns an error; the connection loop ends and the connection closes |
| Capability not granted | Error `ack` sent; connection kept; audit entry written |
| Handler error | Error `ack` sent; connection kept |
| Session expired | Audit entry; connection closed |
| Connection limit reached | Audit entry "connection limit exceeded"; connection closed |
| Missing or short HMAC key at start-up | `log.Fatalf`; process exits ([config/config.go](../../config/config.go) requires at least 32 bytes) |

```mermaid
flowchart TD
    RX["Receive frame"] --> MAC{"MAC valid?"}
    MAC -- "no" --> DROP["return error, close connection"]
    MAC -- "yes" --> SEQ{"sequence in replay window?"}
    SEQ -- "no" --> DROP
    SEQ -- "yes" --> ID{"bound peer matches source and session?"}
    ID -- "no" --> DROP
    ID -- "yes" --> EXP{"session expired?"}
    EXP -- "yes" --> CLOSE["audit, close connection"]
    EXP -- "no" --> CAP{"capability granted?"}
    CAP -- "no" --> EACK["error ack, keep connection"]
    CAP -- "yes" --> DISP["DispatchFor"]
    DISP -- "error" --> EACK
    DISP -- "ok" --> RESP["send response"]
```

## Timeouts and retries

| Timer | Value | Where |
| --- | --- | --- |
| Handshake completion | 10 s, then the server closes the connection | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Idle authenticated connection | 5 min read deadline, re-armed before every `Receive` | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) (`postAuthIdleTimeout`), [core/endpoint.go](../../core/endpoint.go) |
| Challenge validity | 5 min default (`DefaultChallengeTTL`) | [security/auth/identity.go](../../security/auth/identity.go) |
| Session lifetime | 1 h default, `EIPC_SESSION_TTL` | [config/config.go](../../config/config.go) |
| Expired-session sweep | Every 5 min | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Health liveness | Peer is alive if seen within the timeout (15 s default; server uses 5 s interval, 15 s timeout) | [services/health/health.go](../../services/health/health.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Reconnect back-off | `DefaultReconnectPolicy`: 10 retries, 100 ms initial, factor 2, 30 s cap | [core/lifecycle.go](../../core/lifecycle.go) |
| Graceful shutdown | Caller-supplied timeout; returns an error when it expires | [core/lifecycle.go](../../core/lifecycle.go) |
| Read deadline on in-process shm | Accepted and ignored | [transport/transport.go](../../transport/transport.go), [transport/shm/shm.go](../../transport/shm/shm.go) |

The library does not retry sends; `ReconnectPolicy` computes back-off values and the caller decides whether to reconnect.

## Pass, fail and not run (ADR-208)

ADR-208 rule: a timeout or a stub is never a pass. Applied to this repository:

| Item | Classification today | Reason |
| --- | --- | --- |
| `go test -race` in the `test` job of [ci.yml](../../.github/workflows/ci.yml) | Pass or fail of the Go suites | Exercises eIPC code |
| `ctest` in the `c-tests` job of [ci.yml](../../.github/workflows/ci.yml) | Pass or fail of the C suites, Debug build only | The C tests are `assert()`-based; a Release build would compile them out ([README.md](../../README.md)) |
| Python tests run by [run_all_tests.py](../../run_all_tests.py) | Not eIPC evidence | They do not exercise the Go or C code ([README.md](../../README.md)); the script still prints "production-ready tests" |
| EoSim scheduled workflows | Not eIPC evidence | They run EoSim platforms, not eIPC ([simulation-test.yml](../../.github/workflows/simulation-test.yml)) |
| [Dockerfile](../../Dockerfile) build stage | Not run by any workflow; would not be a pass | `cmake ... \|\| true` succeeds even when no CMake project exists |
| deb and rpm packaging in [release.yml](../../.github/workflows/release.yml) | Packaging failures do not fail the job | `fpm ... \|\| true` |
| `chat` and `complete` handlers of `eipc-server` | Stub | Return an echo acknowledgement with a TODO ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)) |
| Coverage | Not run | [codecov.yml](../../codecov.yml) sets a 100 % target, but no workflow produces or uploads coverage |

## Recovery and rollback

- **Connection level.** A failed connection is closed; the client reconnects using its own policy. Session state is in memory, so a server restart invalidates all sessions and clients must authenticate again ([security/auth/identity.go](../../security/auth/identity.go)).
- **Replay state** is per `ServerEndpoint`, so a new connection starts a new sequence window ([core/endpoint.go](../../core/endpoint.go)).
- **No durable outbox or offline queue.** Messages not delivered are reported as errors to the caller (`RouteResult.Err` in [services/broker/broker.go](../../services/broker/broker.go)); nothing is retried or persisted.
- **Release rollback.** Not defined in the repository. `release` is a rolling branch moved to the latest tag by [sync-release-branch.yml](../../.github/workflows/sync-release-branch.yml).

## Logging

- Binaries log with the Go standard `log` package to stderr, with bracketed tags such as `[AUTH]`, `[CAPABILITY]`, `[SESSION]`, `[CONN]` ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- Audit decisions are JSON lines through `audit.Logger` ([services/audit/audit.go](../../services/audit/audit.go)); a failed audit write is logged and does not stop request handling.
- There is no log level, rate limit or structured log format for operational logs.

## Current state

- Go and C use different error vocabularies (Go sentinel values, C enum), and the wire carries free-text error strings.
- Two replay error values exist (`core.ErrReplay` and `replay.ErrReplay`); the endpoint returns the latter.
- Timeouts are fixed constants in the reference server, except session TTL and connection limit, which are configurable.

## Target state (v10.2.1)

- **EC17.** Stable namespaced status and error codes, shared by Go and C and carried on the wire, with unknown-code handling, retryability and side effects; negative tests for unknown code, wrong namespace and success code on a failure path (contract index EC17; EI09).
- **Outcome states.** Results distinguish rejected, expired and outcome unknown from completed (end-to-end flow stage 10; EC10).
- **ADR-208.** CI reports pass, fail and not run separately; stubs, suppressed failures and jobs that do not exercise eIPC are never reported as passes.
- **Offline behaviour.** Offline queue and restart behaviour are designed with eDB (EC10 negative test "offline queue"; G3 "offline, outbox and restart").

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| Error codes are not EC17 namespaced codes and differ between Go, C and the wire | [core/errors.go](../../core/errors.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h), [core/events.go](../../core/events.go) `AckEvent`; contract index EC17 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Suppressed failures and non-eIPC jobs could be read as passes | [Dockerfile](../../Dockerfile), [release.yml](../../.github/workflows/release.yml) `fpm ... \|\| true`, [run_all_tests.py](../../run_all_tests.py), [simulation-test.yml](../../.github/workflows/simulation-test.yml); ADR-208 | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Coverage target configured but never measured | [codecov.yml](../../codecov.yml), [.coveragerc](../../.coveragerc); no coverage step in any workflow | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| No offline queue, outbox or restart recovery for undelivered messages | [services/broker/broker.go](../../services/broker/broker.go) `Route`; G3 row in `architecture.md` §12.1 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
