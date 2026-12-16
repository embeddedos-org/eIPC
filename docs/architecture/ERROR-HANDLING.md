# eIPC: error handling

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Error model and codes

**Go.** Errors are Go `error` values. Sentinel values allow `errors.Is` checks; most call sites wrap them with `fmt.Errorf("...: %w", err)`. Packages that have no sentinel return wrapped standard-library errors or plain `fmt.Errorf` values, so callers can only match them by text.

| Sentinel | Meaning | Defined in | Returned by (non-test code) |
| --- | --- | --- | --- |
| `core.ErrAuth` | Authentication failed | [core/errors.go](../../core/errors.go) | `AuthenticatedPeer.ValidateIdentity` ([core/identity.go](../../core/identity.go)); `CreateChallenge`, `VerifyResponse` ([security/auth/identity.go](../../security/auth/identity.go)); `RecordHeartbeatFor` ([services/health/health.go](../../services/health/health.go)) |
| `core.ErrCapability` | Capability check failed | [core/errors.go](../../core/errors.go) | `ValidateMessage`, `ServerEndpoint.ValidateCapability`, `capability.Checker.Check` |
| `core.ErrIntegrity` | Frame MAC verification failed | [core/errors.go](../../core/errors.go) | `verifyFrameIntegrity` in [core/endpoint.go](../../core/endpoint.go) |
| `core.ErrReplay`, `core.ErrTimeout`, `core.ErrBackpressure` | Replay, timeout, back-pressure | [core/errors.go](../../core/errors.go) | Declared only; no non-test code returns them |
| `replay.ErrReplay` | Replayed, zero or too-old sequence number | [security/replay/tracker.go](../../security/replay/tracker.go) | `Tracker.Check`, hence `ServerEndpoint.Receive` |
| `protocol.ErrBadMagic`, `ErrBadVersion`, `ErrFrameTooLarge` | Frame decode and encode failures | [protocol/frame.go](../../protocol/frame.go) | `Decode`, `Encode` |
| `protocol.ErrTensorDtype`, `ErrTensorDims`, `ErrTensorStrides`, `ErrTensorShmName`, `ErrTensorDigest`, `ErrTensorCaps`, `ErrTensorTooLarge`, `ErrTensorAlign`, `ErrTensorOverlap` | Tensor descriptor validation, decode bounds and registry overlap | [protocol/tensor.go](../../protocol/tensor.go) | `Validate`, `Encode`, `DecodeTensor`, `TensorRegistry.Register` |
| `protocol.ErrTensorNoCapability`, `ErrTensorCapabilityMismatch` | Descriptor without claims; message capability not among the claims | [protocol/tensor_message.go](../../protocol/tensor_message.go) | `MessagePayload`, `TensorFromPayload` and the `core` wrappers |
| `core.ErrNilMessage` | Nil message passed to `ExtractTensor` | [core/tensor_message.go](../../core/tensor_message.go) | `ExtractTensor` |
| `encryption.ErrInvalidKeySize`, `ErrCiphertextTooShort` | AES-256-GCM helper input errors | [security/encryption/aes.go](../../security/encryption/aes.go) | `Encrypt`, `Decrypt` |

Errors without a sentinel, by package (message prefixes as written in the code):

| Package | Error texts | Path |
| --- | --- | --- |
| `transport` | `encode frame`, `write length`, `write frame`, `read length`, `frame too large: N bytes`, `read frame` | [transport/transport.go](../../transport/transport.go) |
| `transport/tcp`, `unix`, `windows` | `tcp listen`, `tcp dial`, `tcp tls dial`, `tcp: not listening`, `tcp accept`; the same for `unix` and `windows pipe`; TLS setup errors (`load key pair`, `read CA file`, `failed to parse CA certificate`, `EIPC_TLS_CERT and EIPC_TLS_KEY must be set together`, `client certificate and key must be set together`) | [transport/tcp/tcp.go](../../transport/tcp/tcp.go), [transport/tcp/tls_config.go](../../transport/tcp/tls_config.go), [transport/unix/unix.go](../../transport/unix/unix.go), [transport/windows/pipe.go](../../transport/windows/pipe.go) |
| `transport/shm` | `frame too large for slot`, `ring buffer full (backpressure)`, `invalid slot length`, `slot data too short`; closed connection wraps `net.ErrClosed` | [transport/shm/shm.go](../../transport/shm/shm.go) |
| `config` | `HMAC key from <source> is N bytes, below the 32-byte minimum`, `read key file`, `EIPC_HMAC_KEY or EIPC_KEY_FILE must be set`, `invalid service name` | [config/config.go](../../config/config.go) |
| `services/*` | `invalid subscriber`, `service_id is required`, `service "x" not found`, `rule action is required`, `open audit log`, `write audit entry` | [services/](../../services/broker/broker.go) |
| `security/keyring` | `key id is required`, `key "x" not found`, `has been revoked`, `has expired`, `generate random key` | [security/keyring/keyring.go](../../security/keyring/keyring.go) |
| `core` lifecycle | `shutdown timed out after <timeout>` | [core/lifecycle.go](../../core/lifecycle.go) |

**C.** Every C API returns `eipc_status_t`: `EIPC_OK` (0) and 16 error values in this order: `EIPC_ERR_NOMEM`, `EIPC_ERR_INVALID`, `EIPC_ERR_IO`, `EIPC_ERR_TIMEOUT`, `EIPC_ERR_AUTH`, `EIPC_ERR_CAPABILITY`, `EIPC_ERR_INTEGRITY`, `EIPC_ERR_REPLAY`, `EIPC_ERR_BACKPRESSURE`, `EIPC_ERR_CONNECT`, `EIPC_ERR_PROTOCOL`, `EIPC_ERR_FRAME_TOO_LARGE`, `EIPC_ERR_BAD_MAGIC`, `EIPC_ERR_BAD_VERSION`, `EIPC_ERR_NOT_FOUND`, `EIPC_ERR_BUFFER` ([sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h)). The easy layer also counts errors in `eipc_easy_stats_t.error_count` ([sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h)).

**On the wire.** A failed request is answered with an `ack` message whose payload has `status: "error"` and a free-text `error` ([core/events.go](../../core/events.go) `AckEvent`; [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)). The C structure has the same two fields, with `status` limited to 32 bytes and `error` to 256 ([sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) `eipc_ack_event_t`). There is no numeric or namespaced error code on the wire. Policy results carry `allowed` and a free-text `reason` (`PolicyResultEvent`).

**Mapping between the three vocabularies.** No mapping is defined in the code. The table lines up the classes by name; the wire carries none of them as a code.

| Class | Go | C | Wire |
| --- | --- | --- | --- |
| Authentication | `core.ErrAuth` | `EIPC_ERR_AUTH` | `ack` text |
| Capability | `core.ErrCapability` | `EIPC_ERR_CAPABILITY` | `ack` text |
| Integrity | `core.ErrIntegrity` | `EIPC_ERR_INTEGRITY` | connection closed |
| Replay | `replay.ErrReplay` | `EIPC_ERR_REPLAY` | connection closed |
| Frame size, magic, version | `protocol.Err*` | `EIPC_ERR_FRAME_TOO_LARGE`, `_BAD_MAGIC`, `_BAD_VERSION` | connection closed |
| Back-pressure | text only (shm) | `EIPC_ERR_BACKPRESSURE` | none |
| Timeout | `net` timeout errors, text | `EIPC_ERR_TIMEOUT` | connection closed |

**Server behaviour by error class** ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go), [core/endpoint.go](../../core/endpoint.go)):

| Condition | Effect |
| --- | --- |
| Integrity, replay or bound-peer identity failure in `Receive` | `Receive` returns an error; the connection loop ends and the connection closes |
| Read deadline cannot be armed | Connection loop ends |
| Capability not granted | Error `ack` sent; connection kept; audit entry written |
| Handler error | Error `ack` sent; connection kept |
| No handler for the message type | Nothing sent; connection kept |
| Response send fails | Connection loop ends |
| Session expired | Audit entry; connection closed |
| Connection limit reached | Audit entry "connection limit exceeded"; connection closed |
| Missing or short HMAC key, TLS setup error, listen error at start-up | `log.Fatalf`; process exits ([config/config.go](../../config/config.go) requires at least 32 bytes) |
| Accept error | `main` returns; the server stops |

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
    DISP -- "ok, response" --> RESP["send response"]
    DISP -- "ok, no response" --> NEXT["next frame"]
```

## Timeouts and retries

| Timer | Value | Where |
| --- | --- | --- |
| Handshake completion | 10 s, then the server closes the connection | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Idle authenticated connection | 5 min read deadline, re-armed before every `Receive` | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) (`postAuthIdleTimeout`), [core/endpoint.go](../../core/endpoint.go) |
| Challenge validity | 5 min default (`DefaultChallengeTTL`), `SetChallengeTTL` | [security/auth/identity.go](../../security/auth/identity.go) |
| Session lifetime | 1 h default, `EIPC_SESSION_TTL` | [config/config.go](../../config/config.go) |
| Expired-session sweep | Every 5 min | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Health liveness | Peer is alive if seen within the timeout (15 s default; server uses 5 s interval, 15 s timeout) | [services/health/health.go](../../services/health/health.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Heartbeat sender | 5 s default interval, priority P3 | [core/lifecycle.go](../../core/lifecycle.go) |
| Reconnect back-off | `DefaultReconnectPolicy`: 10 retries, 100 ms initial, factor 2, 30 s cap | [core/lifecycle.go](../../core/lifecycle.go) |
| Graceful shutdown | Caller-supplied timeout; returns an error when it expires | [core/lifecycle.go](../../core/lifecycle.go) |
| Key expiry | Per key, set at `Generate`, `Store` or `Rotate` | [security/keyring/keyring.go](../../security/keyring/keyring.go) |
| Read deadline on in-process shm | Accepted and ignored | [transport/transport.go](../../transport/transport.go), [transport/shm/shm.go](../../transport/shm/shm.go) |

The library does not retry sends; `ReconnectPolicy` computes back-off values and the caller decides whether to reconnect. A failed heartbeat send is printed to stdout and the sender keeps running. The broker reports each failed delivery in `RouteResult.Err` and does not retry.

## Pass, fail and not run (ADR-208)

ADR-208 rule: a timeout or a stub is never a pass. Applied to this repository:

| Item | Classification today | Reason |
| --- | --- | --- |
| `go test -race` in the `test` job of [ci.yml](../../.github/workflows/ci.yml) | Pass or fail of the Go suites | Exercises eIPC code |
| `ctest` in the `c-tests` job of [ci.yml](../../.github/workflows/ci.yml) | Pass or fail of the C suites, Debug build only | The C tests are `assert()`-based; a Release build would compile them out ([README.md](../../README.md)) |
| `nightly.yml`, `weekly.yml` `report` jobs | Pass or fail of scheduled Go runs | Exercise eIPC code; the report fails when `test` did not succeed |
| Python tests run by [run_all_tests.py](../../run_all_tests.py) | Not eIPC evidence | They do not exercise the Go or C code ([README.md](../../README.md)); the script still prints "production-ready tests" |
| EoSim scheduled workflows | Not eIPC evidence | They run EoSim platforms, not eIPC ([simulation-test.yml](../../.github/workflows/simulation-test.yml)) |
| [Dockerfile](../../Dockerfile) build stage | Not run by any workflow; would not be a pass | `cmake ... \|\| true` succeeds even when no CMake project exists |
| deb and rpm packaging in [release.yml](../../.github/workflows/release.yml) | Packaging failures do not fail the job | `fpm ... \|\| true` |
| `chat` and `complete` handlers of `eipc-server` | Stub | Return an echo acknowledgement with a TODO ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)) |
| Benchmarks ([core/benchmark_test.go](../../core/benchmark_test.go), [protocol/benchmark_test.go](../../protocol/benchmark_test.go)) | Not run in CI | `make bench` only; the latency figures in `docs/performance.md` have no recorded run |
| Coverage | Not run | [codecov.yml](../../codecov.yml) sets a 100 % target, but no workflow produces or uploads coverage |
| Forbidden-flow negative tests (stage 10) | Not run | No such tests exist |

## Recovery and rollback

- **Connection level.** A failed connection is closed; the client reconnects using its own policy. Session state is in memory, so a server restart invalidates all sessions and clients must authenticate again ([security/auth/identity.go](../../security/auth/identity.go)).
- **Replay state** is per `ServerEndpoint`, so a new connection starts a new sequence window ([core/endpoint.go](../../core/endpoint.go)).
- **No durable outbox or offline queue.** Messages not delivered are reported as errors to the caller (`RouteResult.Err` in [services/broker/broker.go](../../services/broker/broker.go)); nothing is retried or persisted.
- **No outcome reconciliation.** There is no state for "outcome unknown"; a caller that loses the connection after a send cannot ask whether the request was executed.
- **Release rollback.** Not defined in the repository. `release` is a rolling branch moved to the latest tag by [sync-release-branch.yml](../../.github/workflows/sync-release-branch.yml).

## Logging

- Binaries log with the Go standard `log` package to stderr, with bracketed tags such as `[CONFIG]`, `[AUTH]`, `[CAPABILITY]`, `[POLICY]`, `[INTENT]`, `[HEARTBEAT]`, `[SESSION]`, `[CONN]`, `[DISPATCH]`, `[SEND]`, `[REGISTRY]`, `[AUDIT]` ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- Audit decisions are JSON lines through `audit.Logger` ([services/audit/audit.go](../../services/audit/audit.go)); a failed audit write is logged and does not stop request handling. The broker and the policy engine discard audit write errors.
- The heartbeat sender prints failures with `fmt.Printf` to stdout ([core/lifecycle.go](../../core/lifecycle.go)).
- There is no log level, rate limit or structured log format for operational logs.

## Current state

- Go and C use different error vocabularies (Go sentinel values, C enum), and the wire carries free-text error strings.
- Two replay error values exist (`core.ErrReplay` and `replay.ErrReplay`); the endpoint returns the latter. `core.ErrTimeout` and `core.ErrBackpressure` are declared but no code returns them.
- Timeouts are fixed constants in the reference server, except session TTL and connection limit, which are configurable.

## Target state (v10.2.1)

- **EC17.** Stable namespaced status and error codes, shared by Go and C and carried on the wire, with unknown-code handling, retryability and side effects; negative tests for unknown code, wrong namespace and success code on a failure path (contract index EC17; EI09).
- **Outcome states.** Results distinguish rejected, expired and outcome unknown from completed (end-to-end flow stage 10; EC10), and a side-effecting request is reconciled, not blindly retried, after a restart (stage 10 "Do not").
- **ADR-208.** CI reports pass, fail and not run separately; stubs, suppressed failures and jobs that do not exercise eIPC are never reported as passes.
- **Offline behaviour.** Offline queue and restart behaviour are designed with eDB (EC10 negative test "offline queue"; G3 "offline, outbox and restart").

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| Error codes are not EC17 namespaced codes and differ between Go, C and the wire | [core/errors.go](../../core/errors.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h), [core/events.go](../../core/events.go) `AckEvent`; contract index EC17 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Suppressed failures and non-eIPC jobs could be read as passes | [Dockerfile](../../Dockerfile), [release.yml](../../.github/workflows/release.yml) `fpm ... \|\| true`, [run_all_tests.py](../../run_all_tests.py), [simulation-test.yml](../../.github/workflows/simulation-test.yml); ADR-208 | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104); EI28 ([.github#61](https://github.com/embeddedos-org/.github/issues/61)) |
| Coverage target configured but never measured | [codecov.yml](../../codecov.yml), [.coveragerc](../../.coveragerc); no coverage step in any workflow | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104); EI28 ([.github#61](https://github.com/embeddedos-org/.github/issues/61)) |
| No offline queue, outbox, restart recovery or outcome reconciliation for undelivered or unconfirmed messages | [services/broker/broker.go](../../services/broker/broker.go) `Route`; G3 row in `architecture.md` §12.1; end-to-end flow stage 10 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
