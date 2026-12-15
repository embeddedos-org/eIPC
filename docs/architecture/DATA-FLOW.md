# eIPC: data flow

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Data objects and formats

| Object | Format | Defined in | Cross-repository contract |
| --- | --- | --- | --- |
| Stream frame | 4-byte big-endian length prefix, then one encoded frame; reads are bounded by the largest frame `Frame.Encode` can produce | [transport/transport.go](../../transport/transport.go) | EC10 framing (eIPC is interim authority) |
| Frame v1 | 16-byte preamble `[magic "EIPC"][version 1][msg_type][flags][header_len][payload_len]`, JSON header, payload, optional 32-byte HMAC-SHA256; header plus payload at most 1 MiB | [protocol/frame.go](../../protocol/frame.go) | EC10 |
| Header | JSON: `service_id`, `session_id`, `request_id`, `sequence`, `timestamp` (RFC 3339 with nanoseconds), `priority`, `capability`, `route`, `payload_format` | [protocol/header.go](../../protocol/header.go), [core/endpoint.go](../../core/endpoint.go) | EC10, EC18 (timestamp, sequence) |
| Message envelope | Go struct `Message` reconstructed from frame and header | [core/message.go](../../core/message.go) | EC10 |
| Message type | One wire byte per type (`i`, `f`, `t`, `a`, `A`, `H`, `R`, `p`, `h`, `u`, `c`, `C`) | [core/endpoint.go](../../core/endpoint.go), [core/types.go](../../core/types.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) | EC10 |
| Event payloads | JSON objects: intent, features, tool request, ack, policy result, heartbeat, audit, chat, completion | [core/events.go](../../core/events.go); C codecs in [sdk/c/src/eipc_json.c](../../sdk/c/src/eipc_json.c) | EC10 (request and result); EC17 (ack `status` and `error`) |
| Encrypted payload | `[nonce:12][ciphertext+tag]`, AES-256-GCM; frame flag `FlagEncrypted` | [security/encryption/aes.go](../../security/encryption/aes.go), [protocol/frame.go](../../protocol/frame.go) | none |
| Tensor descriptor | Descriptor naming a span in a shared-memory segment; only the descriptor crosses the boundary | [protocol/tensor.go](../../protocol/tensor.go), [docs/track1/tensor-transport.md](../track1/tensor-transport.md) | none (eAI model and task semantics are EC11, not used here) |
| Audit entry | JSON line: `timestamp`, `request_id`, `source`, `target`, `action`, `decision`, `result` | [services/audit/audit.go](../../services/audit/audit.go) | none |
| Registry entry | `service_id`, `capabilities`, `versions`, `message_types`, `priority` (in memory) | [services/registry/registry.go](../../services/registry/registry.go) | none |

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

## Persistence

- **None by default.** Registry, broker routes, health state, policy rules, sessions, keyring entries and replay windows are in memory ([services/registry/registry.go](../../services/registry/registry.go), [services/broker/broker.go](../../services/broker/broker.go), [services/health/health.go](../../services/health/health.go), [services/policy/policy.go](../../services/policy/policy.go), [security/auth/identity.go](../../security/auth/identity.go), [security/keyring/keyring.go](../../security/keyring/keyring.go), [security/replay/tracker.go](../../security/replay/tracker.go)). A restart loses them.
- **Audit lines.** `audit.NewFileLogger(path)` appends JSON lines to a file, or to stdout when the path is empty ([services/audit/audit.go](../../services/audit/audit.go)); `eipc-server` passes an empty path ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- **Keys** are read at start-up from environment variables or key files ([config/config.go](../../config/config.go)); eIPC does not write keys to disk.

## Provenance and evidence records produced

| Record | Produced by | ADR relation |
| --- | --- | --- |
| Per-decision audit JSON lines (authentication, capability, policy, connection-limit decisions) | `eipc-server` and the broker and policy services | Operational record; not an ADR-208 typed evidence record |
| `SHA256SUMS.txt`, CycloneDX SBOM `sbom.cdx.json`, SPDX SBOM `sbom.spdx.json`, cosign keyless signature bundles `*.sig.bundle`, optional GPG `.asc` | `release` job of [.github/workflows/release.yml](../../.github/workflows/release.yml) on `v*.*.*` tags | Release artifacts in an allowlisted file (ADR-205 clause 8). Whether past releases carry them is not verified here |
| Test results | `go test` and `ctest` in [.github/workflows/ci.yml](../../.github/workflows/ci.yml) | Job logs only; no typed record per target, operation and artifact (ADR-208) |

## Current state

- eIPC defines wire format v1 and a JSON header; the EC10 contract index row cites eIPC `protocol/*.go` as the current schema reference, while the envelope and payload types it needs also live in `core/` and are mirrored by hand in C.
- Of the EC10 minimum semantics, the header carries identity (`service_id`, `session_id`), sequence, a timestamp, a request ID and a capability ([protocol/header.go](../../protocol/header.go)). It carries no epoch, clock uncertainty, freshness or expiry, units, quality, result ID, or MQTT expiry and correlation.
- Results are acknowledgements with a free-text `status` and optional `error` string ([core/events.go](../../core/events.go) `AckEvent`); the reference server uses `"ok"` and `"error"` ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- Timestamps are wall-clock strings; `sequence` is a per-endpoint counter that starts at 1 for each connection ([core/endpoint.go](../../core/endpoint.go)).

## Target state (v10.2.1)

- **EC10 envelope.** Identity, epoch, sequence, timestamp and clock uncertainty, freshness, units, quality, command and result ID, capability; MQTT expiry and correlation travel in the envelope (contract index; ADR-207 clause 6; EI09). Negative tests: stale, duplicate, wrong units, unknown outcome, offline queue.
- **Request-bound outcomes.** Results distinguish received, authorized, accepted, executing, completed, rejected, expired and outcome unknown (end-to-end flow, stage 10 outputs).
- **EC17 status and error.** Stable namespaced codes with unknown-code handling, retryability and side effects (contract index).
- **EC18 time and counter.** Clock source, uncertainty, epoch, monotonic counter, wrap and reset semantics (contract index).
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
