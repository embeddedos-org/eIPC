# eIPC: component design

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Component table

Owner for every path is the default rule in [CODEOWNERS](../../CODEOWNERS) (`*`, four maintainers); there are no per-path owners. Named owners and backups for organisation roles are open decision OD-7.

| Component | Path | Responsibility |
| --- | --- | --- |
| Message envelope and types | [core/message.go](../../core/message.go), [core/types.go](../../core/types.go) | `Message` (version, type, source, timestamp, session ID, request ID, priority, capability, payload); twelve `MessageType` values; priority lanes P0 to P3; payload formats JSON and MsgPack (identifier only) |
| Event payloads | [core/events.go](../../core/events.go) | Typed JSON payloads: intent, feature stream, tool request, ack, policy result, heartbeat, audit, chat and completion request/response |
| Endpoints | [core/endpoint.go](../../core/endpoint.go) | `Endpoint` interface; `ClientEndpoint` and `ServerEndpoint` build and verify signed frames, map message types to wire bytes, apply replay tracking and peer binding on the server side |
| Authenticated peer | [core/identity.go](../../core/identity.go) | `AuthenticatedPeer` (service ID, session token, capabilities) and envelope identity checks used by endpoints, router, broker and health |
| Router | [core/router.go](../../core/router.go) | Handler registry by message type; `Dispatch`, `DispatchFor` (peer-validated) and priority-ordered batch dispatch |
| Lifecycle helpers | [core/lifecycle.go](../../core/lifecycle.go) | Reconnect back-off policy, heartbeat sender, graceful shutdown with timeout |
| Tensor message binding | [core/tensor_message.go](../../core/tensor_message.go) | Attach or extract a tensor descriptor in a message |
| Wire frame | [protocol/frame.go](../../protocol/frame.go) | Binary frame encode/decode, magic `EIPC`, protocol version 1, 1 MiB header+payload ceiling, flags (HMAC, compress reserved, encrypted), signable bytes |
| Header and codec | [protocol/header.go](../../protocol/header.go), [protocol/codec.go](../../protocol/codec.go) | JSON header (service, session, request, sequence, timestamp, priority, capability, route, payload format); `Codec` interface with JSON implementation |
| Tensor descriptors | [protocol/tensor.go](../../protocol/tensor.go), [protocol/tensor_registry.go](../../protocol/tensor_registry.go), [protocol/tensor_message.go](../../protocol/tensor_message.go) | Zero-copy tensor descriptor format and a registry that rejects overlapping live spans ([docs/track1/tensor-transport.md](../track1/tensor-transport.md)) |
| Transport abstraction | [transport/transport.go](../../transport/transport.go) | `Transport` and `Connection` interfaces; `ConnWrapper` adds a 4-byte length prefix with a bounded read size |
| TCP transport | [transport/tcp/tcp.go](../../transport/tcp/tcp.go), [transport/tcp/tls_config.go](../../transport/tcp/tls_config.go) | TCP listener and dialer with optional TLS and mutual TLS, configured from the environment |
| Unix socket transport | [transport/unix/unix.go](../../transport/unix/unix.go) | Unix domain socket listener and dialer |
| In-process ring buffer | [transport/shm/shm.go](../../transport/shm/shm.go) | Goroutine-to-goroutine ring buffer (not cross-process) |
| Windows transport | [transport/windows/pipe.go](../../transport/windows/pipe.go) | Pipe-style API over TCP `host:port` |
| Authentication | [security/auth/identity.go](../../security/auth/identity.go) | Challenge-response authenticator, session tokens with TTL, challenge TTL, session revocation and cleanup |
| Capabilities | [security/capability/checker.go](../../security/capability/checker.go) | Capability-to-action allowlist with runtime grant and revoke |
| Integrity | [security/integrity/hmac.go](../../security/integrity/hmac.go) | HMAC-SHA256 sign and constant-time verify |
| Replay tracking | [security/replay/tracker.go](../../security/replay/tracker.go) | Sliding-window sequence tracker (default window 128) |
| Encryption helpers | [security/encryption/aes.go](../../security/encryption/aes.go) | AES-256-GCM encrypt/decrypt with random nonce |
| Keyring | [security/keyring/keyring.go](../../security/keyring/keyring.go) | In-memory key store: generate, store, lookup, revoke, rotate, expire |
| Broker | [services/broker/broker.go](../../services/broker/broker.go) | Subscriber table, routes by message type, priority-ordered delivery and fan-out, optional audit |
| Registry | [services/registry/registry.go](../../services/registry/registry.go) | In-memory service registry: capabilities, versions, message types, priority |
| Health | [services/health/health.go](../../services/health/health.go) | Heartbeat recording and liveness by timeout |
| Policy | [services/policy/policy.go](../../services/policy/policy.go) | Rule engine with action classes (safe, controlled, restricted) and verdicts (allow, deny, confirm) |
| Audit | [services/audit/audit.go](../../services/audit/audit.go) | `Logger` interface; `FileLogger` writes JSON lines to a file or stdout |
| Configuration | [config/config.go](../../config/config.go) | HMAC keys (global and per service), session TTL, connection limit, listen address, TLS switches |
| `eipc-server` | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) | Reference server: example service and capability tables, handshake, per-connection loop, uses audit, health and registry |
| `eipc-client` | [cmd/eipc-client/main.go](../../cmd/eipc-client/main.go) | Reference client |
| `eipc-cli` | [cmd/eipc-cli/main.go](../../cmd/eipc-cli/main.go) | Debugging tool with `send`, `listen` and `ping` |
| C SDK core | [sdk/c/src/](../../sdk/c/src/eipc_frame.c), [sdk/c/include/eipc.h](../../sdk/c/include/eipc.h), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) | Frame encode/decode, HMAC-SHA256 (own SHA-256), JSON payload codecs, socket transport, client and server |
| C SDK easy layer | [sdk/c/src/eipc_easy.c](../../sdk/c/src/eipc_easy.c), [sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h) | Convenience client and server API with statistics |

## Public interfaces

| Interface | Kind | Defined in |
| --- | --- | --- |
| Go module `github.com/embeddedos-org/eipc` | Go packages `core`, `protocol`, `transport/...`, `security/...`, `services/...`, `config` | [go.mod](../../go.mod) |
| `core.Endpoint` (`Send`, `Receive`, `Close`) | Go interface | [core/endpoint.go](../../core/endpoint.go) |
| `transport.Transport`, `transport.Connection` | Go interfaces | [transport/transport.go](../../transport/transport.go) |
| `protocol.Codec` | Go interface | [protocol/codec.go](../../protocol/codec.go) |
| `audit.Logger` | Go interface | [services/audit/audit.go](../../services/audit/audit.go) |
| Wire format v1 | `[magic:4][version:2][msg_type:1][flags:1][header_len:4][payload_len:4][header][payload][mac:32?]`, carried with a 4-byte length prefix on stream transports | [protocol/frame.go](../../protocol/frame.go), [transport/transport.go](../../transport/transport.go) |
| C API `eipc_*` and `eipc_easy_*` | C headers; CMake package `eipc` with targets `eipc::eipc`, `eipc::easy` | [sdk/c/include/eipc.h](../../sdk/c/include/eipc.h), [sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h), [sdk/c/cmake/eipcConfig.cmake.in](../../sdk/c/cmake/eipcConfig.cmake.in) |
| Environment variables | `EIPC_HMAC_KEY`, `EIPC_KEY_FILE`, per-service variants, `EIPC_SESSION_TTL`, `EIPC_MAX_CONNECTIONS`, `EIPC_LISTEN_ADDR`, `EIPC_TLS_CERT`, `EIPC_TLS_KEY`, `EIPC_TLS_CA`, `EIPC_TLS_AUTO_CERT` | [config/config.go](../../config/config.go), [transport/tcp/tcp.go](../../transport/tcp/tcp.go) |
| CLI | `eipc-cli send\|listen\|ping --addr HOST:PORT` | [cmd/eipc-cli/main.go](../../cmd/eipc-cli/main.go) |

## Component diagram

```mermaid
flowchart TB
    subgraph cmd["cmd/"]
        SRV["eipc-server"]
        CL["eipc-client"]
        CLI["eipc-cli"]
    end
    subgraph services["services/"]
        BRK["broker"]
        REG["registry"]
        HLT["health"]
        POL["policy"]
        AUD["audit"]
    end
    subgraph core["core/"]
        EP["Endpoint (client, server)"]
        RTR["Router"]
        PEER["AuthenticatedPeer"]
    end
    subgraph security["security/"]
        AUTH["auth"]
        CAP["capability"]
        INT["integrity"]
        RPL["replay"]
        ENC["encryption"]
        KR["keyring"]
    end
    PROTO["protocol/ (frame, header, codec, tensor)"]
    TR["transport/ (tcp, unix, shm, windows)"]
    CFG["config/"]
    CSDK["sdk/c (separate C implementation)"]
    SRV --> CFG
    SRV --> AUTH
    SRV --> CAP
    SRV --> AUD
    SRV --> HLT
    SRV --> REG
    SRV --> RTR
    SRV --> TR
    CL --> EP
    CLI --> EP
    BRK --> REG
    BRK --> AUD
    POL --> AUD
    BRK --> PEER
    HLT --> PEER
    RTR --> PEER
    EP --> INT
    EP --> RPL
    EP --> PROTO
    EP --> TR
    AUTH --> PEER
    TR --> PROTO
    CSDK -. "same wire format v1" .- PROTO
```

Import edges for `cmd/eipc-server` are taken from its import block ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)). `services/broker` and `services/policy` are not imported by any binary in this repository; they are library components exercised by their own package tests.

## Extension points

| Extension point | Mechanism | Path |
| --- | --- | --- |
| New transport | Implement `transport.Transport` and `transport.Connection` | [transport/transport.go](../../transport/transport.go) |
| New payload encoding | Implement `protocol.Codec`; the header carries a `payload_format` byte (`PayloadMsgPack` is defined, no codec is implemented) | [protocol/codec.go](../../protocol/codec.go), [core/types.go](../../core/types.go) |
| New message type | Add a `MessageType` and its wire byte in both Go and C | [core/types.go](../../core/types.go), [core/endpoint.go](../../core/endpoint.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) |
| New handler | `Router.Handle(type, fn)` | [core/router.go](../../core/router.go) |
| Audit sink | Implement `audit.Logger` | [services/audit/audit.go](../../services/audit/audit.go) |
| Policy rules | `Engine.AddRule` / `RemoveRule` | [services/policy/policy.go](../../services/policy/policy.go) |

## Current state

- The Go library and the C SDK are two separate implementations of wire format v1. The C header states that frame flags, message-type bytes and priority lanes match the Go values ([sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h)); the C SDK implements a subset of the Go package set (framing, HMAC, JSON payloads, socket transport, client, server, easy layer).
- No test builds the Go and C implementations together and exchanges frames between them; Go tests run in the `test` job and C tests in the `c-tests` job of [ci.yml](../../.github/workflows/ci.yml), separately.
- The five services are in-memory, in-process components; none runs as its own process.
- The policy engine ships a default rule set (`LoadSafeDefaults`) whose action classes name device-write, actuator, firmware-update and policy-modify actions ([services/policy/policy.go](../../services/policy/policy.go)), and the reference server's example capability table names device and system actions ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).

## Target state (v10.2.1)

- **Service boundary decision (EI21, EI09).** Each of broker, registry, health, policy and audit is recorded as "stays transport-local in eIPC" or "moves to eSec or eDB"; components that move are moved with tests. The target owners are eSec for policy, identity and audit (Z1, `eos-trustd` and `eos-auditd`) and eDB for events and provenance (ADR-207 clause 3; `architecture.md` §5.1).
- **No physical control authority.** Transport-level capabilities do not grant physical control (`architecture.md` §2; ADR-207 clause 2). Any action-class policy that names actuators or updates is either removed from eIPC or delegated to the eSec policy owner.
- **One framing definition for two languages.** Go and C stay byte-compatible on wire format v1, proven by shared vectors or an interoperability test (adoption map: C SDK parity; ADR-203 clause 3: generated bindings are derived, never parallel normative schemas).
- **`eipc-server` labelled a demo** (adoption map; `architecture.md` §5.1).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| Broker, registry, health, policy and audit have no recorded boundary decision | [services/](../../services/broker/broker.go) holds all five; no decision record in the repository | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)); EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Policy authority overlaps the eSec target: eIPC defines action classes and verdicts for actuator, firmware-update and policy-modify actions | [services/policy/policy.go](../../services/policy/policy.go) `LoadSafeDefaults`; [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) capability table; ADR-207 clauses 2 and 3 | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)) |
| C SDK parity and Go-C interoperability are not tested | No test or CI job builds both implementations together; [sdk/c/tests/CMakeLists.txt](../../sdk/c/tests/CMakeLists.txt) registers C-only tests | [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) (adoption action "C SDK parity") |
| Two hand-maintained definitions of message types, flags and priorities (Go and C) instead of one normative schema with derived bindings | [core/types.go](../../core/types.go), [core/endpoint.go](../../core/endpoint.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h); ADR-203 clause 3 | EI02 ([embeddedos-stack#67](https://github.com/embeddedos-org/embeddedos-stack/issues/67)) |
| Health service tracks heartbeat liveness only; the design's health states distinguish process alive, service ready, stream fresh and workflow healthy | [services/health/health.go](../../services/health/health.go) (`PeerStatus`, `IsAlive`); end-to-end flow stage 10 outputs | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)) |
| No per-path owners or backup owner | [CODEOWNERS](../../CODEOWNERS) has one `*` rule; named owners and backups are open decision OD-7 | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
