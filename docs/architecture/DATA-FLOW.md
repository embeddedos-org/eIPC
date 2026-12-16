# eIPC: data flow

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Data objects and formats

| Object | Format | Defined in | Cross-repository contract |
| --- | --- | --- | --- |
| Stream frame | 4-byte big-endian length prefix, then one encoded frame; reads are bounded by the largest frame `Frame.Encode` can produce (16 + 1,048,576 + 32 bytes) | [transport/transport.go](../../transport/transport.go) `maxEncodedFrameSize`; C `EIPC_MAX_WIRE_FRAME` in [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) | EC10 framing (eIPC is interim authority) |
| Frame v1 | 16-byte preamble `[magic "EIPC"][version 1][msg_type][flags][header_len][payload_len]`, JSON header, payload, optional 32-byte HMAC-SHA256; header plus payload at most 1 MiB | [protocol/frame.go](../../protocol/frame.go) | EC10 |
| Header | JSON: `service_id`, `session_id`, `request_id`, `sequence`, `timestamp` (RFC 3339 with nanoseconds), `priority`, `capability` (omitted when empty), `route` (omitted when empty; no endpoint sets it), `payload_format` | [protocol/header.go](../../protocol/header.go), [core/endpoint.go](../../core/endpoint.go) | EC10, EC18 (timestamp, sequence) |
| Message envelope | Go struct `Message` reconstructed from frame and header; C `eipc_message_t` with fixed 64-byte strings and a 4,096-byte payload | [core/message.go](../../core/message.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) | EC10 |
| Message type | One wire byte per type: `i` intent, `f` features, `t` tool_request, `a` ack, `A` auth, `H` challenge, `R` auth_response, `p` policy_result, `h` heartbeat, `u` audit, `c` chat, `C` complete | [core/endpoint.go](../../core/endpoint.go) `MsgTypeToByte`; nine of them in [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) | EC10 |
| Priority | `priority` byte 0 to 3: P0 control-critical, P1 interactive (default of `NewMessage`), P2 telemetry, P3 debug/audit bulk | [core/types.go](../../core/types.go) | none |
| Event payloads | JSON objects: `IntentEvent`, `FeatureStreamEvent`, `ToolRequestEvent`, `AckEvent`, `PolicyResultEvent`, `HeartbeatEvent`, `AuditEvent`, `ChatRequestEvent`/`ChatResponseEvent`, `CompleteRequestEvent`/`CompleteResponseEvent` | [core/events.go](../../core/events.go); C codecs in [sdk/c/src/eipc_json.c](../../sdk/c/src/eipc_json.c) | EC10 (request and result); EC17 (ack `status` and `error`) |
| Handshake payloads | `auth` carries `{"service_id"}`; `challenge` carries the nonce; `auth_response` carries the HMAC over the nonce, then the result | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) `handleConnection`, [cmd/eipc-client/main.go](../../cmd/eipc-client/main.go) | none |
| Encrypted payload | `[nonce:12][ciphertext+tag]`, AES-256-GCM; frame flag `FlagEncrypted` | [security/encryption/aes.go](../../security/encryption/aes.go), [protocol/frame.go](../../protocol/frame.go) | none |
| Tensor descriptor | Big-endian binary: `[dtype:1][ndim:1][shape: ndim×int64][strides: ndim×int64][shm_name_len:2][shm_name][offset:8][size:8][ncap:2]{[cap_len:2][cap]}[digest_len:2][digest]`; dtype values are a hand-copied subset of eAI `eai_dtype_t` (7 of its 9 values at eAI `f90c374`; no `Q4_1` or `INT32`); digest is `sha256:` plus 64 hex characters; only the descriptor crosses the boundary | [protocol/tensor.go](../../protocol/tensor.go), [docs/track1/tensor-transport.md](../track1/tensor-transport.md) | none (no contract-index row; gap below) |
| Audit entry | JSON line: `timestamp`, `request_id`, `source`, `target`, `action`, `decision`, `result` | [services/audit/audit.go](../../services/audit/audit.go) | none |
| Registry entry | `service_id`, `capabilities`, `versions`, `message_types`, `priority` (in memory) | [services/registry/registry.go](../../services/registry/registry.go) | none |
| Policy result | `Allowed`, `Verdict` (allow, deny, confirm), `Reason`, `RequestID`, `Timestamp` (in memory) | [services/policy/policy.go](../../services/policy/policy.go) | none |

## Flow diagram

```mermaid
sequenceDiagram
    participant App as Sender process
    participant CE as ClientEndpoint
    participant T as Transport (TCP, Unix, shm)
    participant SE as ServerEndpoint
    participant R as Router or Broker
    participant H as Handler
    participant A as Audit logger
    App->>CE: Message (type, source, payload)
    CE->>CE: build JSON header, assign sequence
    CE->>CE: sign preamble+header+payload (HMAC-SHA256)
    CE->>T: length-prefixed frame
    T->>SE: frame
    SE->>SE: verify MAC, decode header
    SE->>SE: replay window check on sequence
    SE->>SE: bound-peer identity check (source, session)
    SE->>R: Message
    R->>H: dispatch by type (P0 first in batches)
    H->>A: decision record (JSON line)
    H-->>SE: optional response Message
    SE-->>CE: signed response frame
```

The steps are those of `ClientEndpoint.Send`, `ServerEndpoint.Receive` and `ServerEndpoint.Send` in [core/endpoint.go](../../core/endpoint.go), `Router` in [core/router.go](../../core/router.go) and the handlers in [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go).

### Tensor descriptor path

```mermaid
sequenceDiagram
    participant P as Producer (for example an inference worker)
    participant REG as TensorRegistry
    participant CORE as core.AttachTensor
    participant EP as ClientEndpoint
    participant C as Consumer
    P->>REG: Register(descriptor) (refuses overlap in the same shm name)
    P->>CORE: AttachTensor(descriptor)
    CORE->>CORE: Validate, MessagePayload (capability = first claim)
    CORE->>EP: Message{Capability, Payload = descriptor bytes}
    EP->>C: signed frame
    C->>C: ExtractTensor: capability must be one of the claims
    C->>C: map shm_name at offset..offset+size (not implemented: phase 3)
```

Sources: [protocol/tensor_registry.go](../../protocol/tensor_registry.go), [protocol/tensor_message.go](../../protocol/tensor_message.go), [core/tensor_message.go](../../core/tensor_message.go), [docs/track1/tensor-transport.md](../track1/tensor-transport.md) §2 and §5.

## Flow-matrix rows eIPC takes part in

From the baseline [flow matrix](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/baseline/flow-matrix.csv). "Role" is the role the design text gives eIPC or that its code takes; "mechanism today" names the code. Forbidden flows F28 to F34 are listed in [SECURITY-ARCHITECTURE.md](SECURITY-ARCHITECTURE.md#forbidden-flows-the-design-requires-eipc-to-deny).

| Flow | Source to destination (class, transport candidate) | Required authority or constraint | Negative acceptance | eIPC role | Mechanism today | Status |
| --- | --- | --- | --- | --- | --- | --- |
| flow F06 | Z2 operator API to Z1 trustd (authorize, local IPC) | Verified user, operation and target scope | Wrong role, expired approval | Candidate carrier (§5.2 same-host row) | Peer authentication, session TTL, capability field ([core/endpoint.go](../../core/endpoint.go), [security/auth/identity.go](../../security/auth/identity.go)) | Partial: no user or target-scope field; no role check beyond capability names |
| flow F07 | Z2 workflowd to Z1 trustd (authorize, local IPC) | Task or agent identity and exact args and expected state | Deny changed args or revoked capability | Candidate carrier | Capability grant and runtime `Revoke` ([security/capability/checker.go](../../security/capability/checker.go)) | Partial: no argument digest or expected-state field |
| flow F08 | Z2 operator API or workflowd to Z2 deviced (request, scoped local IPC) | Current decision and allowed operation | Reject unauthorized or expired request | Candidate carrier | Capability check and error `ack` ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)) | Partial: no decision reference and no per-request expiry |
| flow F04 | Z0 capture to Z3 inference worker (data, bounded read buffer or granted handle) | Scope, lifetime, no write to controller memory | Deny invalid handles and stale completion | Carrier of the handle | Descriptor `Validate`, capability binding, registry overlap refusal | Partial: no lifetime or completion state; cross-process mapping not implemented |
| flow F14 | Z2 aid manager to Z3 model worker (inference, restricted worker IPC) | Admitted model, bounded buffer and deadline | Unsupported backend, invalid buffer, timeout | Candidate carrier | `ModelDigest` reference and decode bounds ([protocol/tensor.go](../../protocol/tensor.go)) | Partial: no deadline field |
| flow F15 | Z3 model worker to Z2 aid/eventd (observation, typed output) | Model and version, quality, status, no authority | Mock or invalid output rejected | Candidate carrier | none | Not implemented: no observation payload |
| flow F17 | Z2/Z1 authorized producer to Z1 auditd (audit, append API) | Correlation IDs, bounded redacted record | Deny deletion and unbounded log pressure | Producer | `audit.Logger` with `Log` and `Close` only ([services/audit/audit.go](../../services/audit/audit.go)) | Partial: local JSON lines; no `auditd`; no correlation ID beyond `request_id` |
| flow F24 | Z5 CI to Z5 independent signer (candidate and evidence) | Source digest, tests, role separation | Unapproved candidate rejected; no key export | Producer of the candidate | `release` job of [release.yml](../../.github/workflows/release.yml) | Partial (EI27) |
| flow F25 | Z5 independent signer to Z6 artifact service (release) | Signed manifest and actual artifact digest | Consumer verification failure | Producer | `SHA256SUMS.txt` and cosign bundles attached to the GitHub release | Partial: no signed manifest (EC07) |
| flow F05 | Z0 device publisher to Z2 broker/eventd (event, authenticated device link or MQTT) | ACL, schema, epoch, freshness | Broker loss, duplicate, malformed event | None (devices use MQTT through `eos/net`) | none | Not applicable |
| flow F13, flow F16 | Agent tool API; media frame handle | As the matrix | As the matrix | None | `tool_request` type only | Not applicable |

## Persistence

- **None by default.** Registry, broker routes, health state, policy rules, sessions, keyring entries, tensor registry spans and replay windows are in memory ([services/registry/registry.go](../../services/registry/registry.go), [services/broker/broker.go](../../services/broker/broker.go), [services/health/health.go](../../services/health/health.go), [services/policy/policy.go](../../services/policy/policy.go), [security/auth/identity.go](../../security/auth/identity.go), [security/keyring/keyring.go](../../security/keyring/keyring.go), [protocol/tensor_registry.go](../../protocol/tensor_registry.go), [security/replay/tracker.go](../../security/replay/tracker.go)). A restart loses them.
- **Audit lines.** `audit.NewFileLogger(path)` appends JSON lines to a file opened with mode 0600, or writes to stdout when the path is empty ([services/audit/audit.go](../../services/audit/audit.go)); `eipc-server` passes an empty path ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- **Keys** are read at start-up from environment variables or key files ([config/config.go](../../config/config.go)); eIPC does not write keys to disk.
- **Shared memory.** `transport/shm` holds frames in a process-local byte slice ([transport/shm/shm.go](../../transport/shm/shm.go)); nothing is mapped or persisted.

## Provenance and evidence records produced

| Record | Produced by | ADR relation |
| --- | --- | --- |
| Per-decision audit JSON lines (authentication, capability, policy, connection-limit and broker-delivery decisions) | `eipc-server` and the broker and policy services | Operational record; not an ADR-208 typed evidence record |
| `SHA256SUMS.txt`, CycloneDX SBOM `sbom.cdx.json`, SPDX SBOM `sbom.spdx.json`, cosign keyless signature bundles `*.sig.bundle`, optional GPG `.asc` | `release` job of [.github/workflows/release.yml](../../.github/workflows/release.yml) on `v*.*.*` tags | Release artifacts in an allowlisted file (ADR-205 clause 8). Whether past releases carry them is not verified here |
| Cross-compiled binaries `eipc-binaries` (14-day retention) and tag tarballs | `cross` and `release` jobs of [ci.yml](../../.github/workflows/ci.yml) | Second release path (EI27); no checksum or signature |
| Test results | `go test` and `ctest` in [.github/workflows/ci.yml](../../.github/workflows/ci.yml) | Job logs only; no typed record per target, operation and artifact (ADR-208) |
| EoSim validation artefacts `eosim-validation-*` | [simulation-test.yml](../../.github/workflows/simulation-test.yml), [qemu-test.yml](../../.github/workflows/qemu-test.yml) | Not eIPC evidence (they do not build or run eIPC) |

## Current state

- eIPC defines wire format v1 and a JSON header; the EC10 contract index row cites eIPC `protocol/*.go` as the current schema reference, while the envelope and payload types it needs also live in `core/` and are mirrored by hand in C.
- Of the EC10 minimum semantics, the header carries identity (`service_id`, `session_id`), sequence, a timestamp, a request ID and a capability ([protocol/header.go](../../protocol/header.go)). It carries no epoch, clock uncertainty, freshness or expiry, units, quality, result ID, or MQTT expiry and correlation.
- Results are acknowledgements with a free-text `status` and optional `error` string ([core/events.go](../../core/events.go) `AckEvent`); the reference server uses `"ok"` and `"error"` ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- Timestamps are wall-clock strings; `sequence` is a per-endpoint counter that starts at 1 for each connection ([core/endpoint.go](../../core/endpoint.go)). A timestamp that does not parse becomes the zero time without an error.
- The `features` message type carries a free-form map ([core/events.go](../../core/events.go) `FeatureStreamEvent`); there is no data class, sequence-gap or loss counter for streams, which register entry D07 asks for.
- The only correlation value that crosses components is `request_id`; register entry E03 asks for a correlation ID across event, task, policy and action outcome, carried by an "eIPC/eFlow/eDB trace contract" that the contract index does not contain.

## Target state (v10.2.1)

- **EC10 envelope.** Identity, epoch, sequence, timestamp and clock uncertainty, freshness, units, quality, command and result ID, capability; MQTT expiry and correlation travel in the envelope (contract index; ADR-207 clause 6; EI09). Negative tests: stale, duplicate, wrong units, unknown outcome, offline queue.
- **Request-bound outcomes.** Results distinguish received, authorized, accepted, executing, completed, rejected, expired and outcome unknown (end-to-end flow, stage 10 outputs).
- **EC17 status and error.** Stable namespaced codes with unknown-code handling, retryability and side effects (contract index).
- **EC18 time and counter.** Clock source, uncertainty, epoch, monotonic counter, wrap and reset semantics (contract index).
- **Trace and streaming.** A correlation ID carried across event, task, policy and action outcome (E03); bounded buffers per data class with loss and freshness recorded (D07).
- **Local-IPC flows.** If eIPC is selected as the binding for flows F06, F07, F08 and F14, its envelope carries the authority fields those rows require (user and target scope, argument digest and expected state, decision reference and expiry, deadline).
- **Schema home.** The normative framing schema stays domain-owned by eIPC and is referenced from the contract index; generated bindings are derived (ADR-203 clauses 3 and 4; OD-4).
- **Evidence.** Test results that support a G3 claim are typed records per target, operation and artifact, and a timeout or stub is never a pass (ADR-208).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| EC10 envelope lacks epoch, clock uncertainty, freshness or expiry, units, quality, result ID and MQTT expiry and correlation | [protocol/header.go](../../protocol/header.go); contract index EC10 `minimum_semantics` | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Result states are free text, not the request-bound outcome set of stage 10 | [core/events.go](../../core/events.go) `AckEvent.Status`; end-to-end flow stage 10 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| No EC18 epoch, clock-source, wrap or reset semantics for `timestamp` and `sequence` | [protocol/header.go](../../protocol/header.go), [core/endpoint.go](../../core/endpoint.go); contract index EC18 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| The EC10 schema reference names `protocol/*.go`, but envelope and payload types live in `core/` and in a hand-written C header; there is no machine-readable schema and no shared conformance vectors | [core/types.go](../../core/types.go), [core/events.go](../../core/events.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h); contract index EC10 `current_schema_ref` | EI02 ([embeddedos-stack#67](https://github.com/embeddedos-org/embeddedos-stack/issues/67)) |
| No ADR-208 typed evidence records for the G3 properties (authenticated peers, replay and freshness, restart, result semantics) | CI produces job logs only ([.github/workflows/ci.yml](../../.github/workflows/ci.yml)); `architecture.md` §12.1 G3 row, evidence "TBD" | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Register entry E03 (and S2-25) names an "eIPC/eFlow/eDB trace contract" for a correlation ID across event, task, policy and action outcome; the contract index has no such row and no backlog item carries E03 | Capability register E03 owner and acceptance; contract index EC01 to EC19; [protocol/header.go](../../protocol/header.go) carries only `request_id` | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Register entry D07 (and S2-18) asks eIPC streaming to bound buffers per data class and record loss and freshness; the stream path has back-pressure only, and no backlog item carries D07 | [transport/shm/shm.go](../../transport/shm/shm.go) `Write`; [core/events.go](../../core/events.go) `FeatureStreamEvent`; capability register D07 acceptance | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| The tensor descriptor format that eIPC produces has no contract-index row (its dtype values are copied by hand from eAI `eai_dtype_t`, and no eAI code at `f90c374` reads the descriptor); flows F04 and F14 name a "granted handle" and "restricted worker IPC" without a contract | [protocol/tensor.go](../../protocol/tensor.go) wire format; [docs/track1/tensor-transport.md](../track1/tensor-transport.md); contract index (EC11 model bundle and EC19 media buffer are different objects) | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
