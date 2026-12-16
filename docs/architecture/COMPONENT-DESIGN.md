# eIPC: component design

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

This file has one subsection per subsystem found by `git ls-files` at ae9714e (16 subsystems; the [coverage table](README.md#subsystem-coverage) lists them). Function, type and constant names are the ones in the cited files. Test counts are the number of `func Test…`, `func Fuzz…` and `func Benchmark…` declarations in the package's `*_test.go` files; a count says a test exists, not that it passes.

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
| `eipc-client` | [cmd/eipc-client/main.go](../../cmd/eipc-client/main.go) | Reference client that runs the handshake as `nia.min` |
| `eipc-cli` | [cmd/eipc-cli/main.go](../../cmd/eipc-cli/main.go) | Debugging tool with `send`, `listen` and `ping` |
| C SDK core | [sdk/c/src/](../../sdk/c/src/eipc_frame.c), [sdk/c/include/eipc.h](../../sdk/c/include/eipc.h), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) | Frame encode/decode, HMAC-SHA256 (own SHA-256), JSON payload codecs, socket transport, client and server |
| C SDK easy layer | [sdk/c/src/eipc_easy.c](../../sdk/c/src/eipc_easy.c), [sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h) | Convenience client and server API with statistics |
| Example | [examples/hello-eipc/](../../examples/hello-eipc/README.md) | Minimal TCP client and server |
| Repository test suites | [tests/](../../tests/integration_test.go) | Go integration, security and stress tests; Python scripts that do not exercise eIPC code |
| CI and automation | [.github/workflows/](../../.github/workflows/ci.yml), [.github/dependabot.yml](../../.github/dependabot.yml), [.github/PULL_REQUEST_TEMPLATE.md](../../.github/PULL_REQUEST_TEMPLATE.md) | 15 workflow files, dependency updates, PR template |
| Build and packaging | [Makefile](../../Makefile), [Dockerfile](../../Dockerfile), [Doxyfile](../../Doxyfile), [mkdocs.yml](../../mkdocs.yml), [run_all_tests.py](../../run_all_tests.py), [codecov.yml](../../codecov.yml), [.coveragerc](../../.coveragerc) | Local build targets, container recipe, documentation generators, coverage configuration |
| Documentation | [docs/](../architecture.md) | Design notes, API reference, book, compliance documents, wiki, product page, media |
| Promotional media | [promo/](../../promo/promo_scene.py) | Manim scene and narration generator for the promo video |
| Agent scaffolding | [.ai/](../../.ai/architect.md), root process files, [llms.txt](../../llms.txt) | Role briefs and working rules for coding agents; LLM-facing index |
| Metadata and governance | [LICENSE](../../LICENSE), [NOTICE](../../NOTICE), [.reuse/dep5](../../.reuse/dep5), [CITATION.cff](../../CITATION.cff), [CODEOWNERS](../../CODEOWNERS), [SECURITY.md](../../SECURITY.md), [CONTRIBUTING.md](../../CONTRIBUTING.md), [CODE_OF_CONDUCT.md](../../CODE_OF_CONDUCT.md), [CHANGELOG.md](../../CHANGELOG.md) | Licence, citation, review rule, disclosure route, history |

## Public interfaces

| Interface | Kind | Defined in |
| --- | --- | --- |
| Go module `github.com/embeddedos-org/eipc` | Go packages `core`, `protocol`, `transport/...`, `security/...`, `services/...`, `config` | [go.mod](../../go.mod) |
| `core.Endpoint` (`Send`, `Receive`, `Close`) | Go interface | [core/endpoint.go](../../core/endpoint.go) |
| `transport.Transport` (`Listen`, `Dial`, `Accept`, `Close`), `transport.Connection` (`Send`, `Receive`, `RemoteAddr`, `SetReadDeadline`, `Close`) | Go interfaces | [transport/transport.go](../../transport/transport.go) |
| `protocol.Codec` (`Marshal`, `Unmarshal`) | Go interface | [protocol/codec.go](../../protocol/codec.go) |
| `audit.Logger` (`Log`, `Close`) | Go interface | [services/audit/audit.go](../../services/audit/audit.go) |
| `core.HandlerFunc func(msg Message) (*Message, error)` | Go function type | [core/router.go](../../core/router.go) |
| Wire format v1 | `[magic:4][version:2][msg_type:1][flags:1][header_len:4][payload_len:4][header][payload][mac:32?]`, carried with a 4-byte length prefix on stream transports | [protocol/frame.go](../../protocol/frame.go), [transport/transport.go](../../transport/transport.go) |
| Tensor descriptor wire format | `[dtype:1][ndim:1][shape][strides][shm_name][offset:8][size:8][caps][digest]`, big-endian | [protocol/tensor.go](../../protocol/tensor.go) |
| C API `eipc_*` and `eipc_easy_*` | C headers; CMake package `eipc` with targets `eipc::eipc`, `eipc::easy` | [sdk/c/include/eipc.h](../../sdk/c/include/eipc.h), [sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h), [sdk/c/cmake/eipcConfig.cmake.in](../../sdk/c/cmake/eipcConfig.cmake.in) |
| Environment variables | `EIPC_HMAC_KEY`, `EIPC_KEY_FILE`, `EIPC_HMAC_KEY_<SERVICE>`, `EIPC_KEY_FILE_<SERVICE>`, `EIPC_SESSION_TTL`, `EIPC_MAX_CONNECTIONS`, `EIPC_LISTEN_ADDR`, `EIPC_TLS_CERT`, `EIPC_TLS_KEY`, `EIPC_TLS_CA`, `EIPC_TLS_AUTO_CERT` | [config/config.go](../../config/config.go), [transport/tcp/tcp.go](../../transport/tcp/tcp.go) |
| CLI | `eipc-server [addr]`; `eipc-client [addr]`; `eipc-cli send\|listen\|ping --addr HOST:PORT` (`send` also takes `--type`, `--payload`, `--source`, `--cap`) | [cmd/](../../cmd/eipc-cli/main.go) |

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
        ENC["encryption (no importer)"]
        KR["keyring (no importer)"]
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

Edges are taken from the `import` blocks of the non-test Go files at ae9714e; `services/registry` and `security/capability` also import `core`, for types and `core.ErrCapability` only, and those edges are omitted from the diagram ([DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md#internal-package-graph) lists them). `services/broker`, `services/policy`, `security/encryption` and `security/keyring` are not imported by any binary or other package in this repository; they are library components exercised by their own package tests.

## Subsystems

### 1. core: message envelope, endpoints, router

- **Path:** [core/](../../core/endpoint.go) (9 source files, 393 lines in `endpoint.go`).
- **Responsibility:** the envelope every caller sees, the two endpoint roles that turn envelopes into signed frames and back, identity binding of a connection to an authenticated peer, dispatch by message type and priority, and connection lifecycle helpers.
- **Public interface:** `Message`, `NewMessage`, `MessageType` constants `TypeIntent` … `TypeComplete` ([core/types.go](../../core/types.go)), `Priority` `PriorityP0`…`PriorityP3`, `PayloadFormat` `PayloadJSON`/`PayloadMsgPack`, `ProtocolVersion`; `Endpoint`, `NewClientEndpoint(conn, codec, hmacKey, sessionID)`, `NewServerEndpoint(conn, codec, hmacKey)`, `ServerEndpoint.BindPeer`, `BoundPeer`, `SetPeerCapabilities`, `ValidateCapability`, `SetReadDeadline`, `RemoteAddr`, `MsgTypeToByte` ([core/endpoint.go](../../core/endpoint.go)); `AuthenticatedPeer.ValidateIdentity`, `ValidateMessage` ([core/identity.go](../../core/identity.go)); `Router`, `NewRouter`, `Handle`, `Dispatch`, `DispatchFor`, `DispatchBatch`, `DispatchBatchFor`, `DispatchResult` ([core/router.go](../../core/router.go)); `ReconnectPolicy`, `DefaultReconnectPolicy`, `Backoff`, `HeartbeatConfig`, `HeartbeatSender`, `NewHeartbeatSender`, `Start`, `Stop`, `GracefulShutdown` ([core/lifecycle.go](../../core/lifecycle.go)); `AttachTensor`, `ExtractTensor`, `ErrNilMessage` ([core/tensor_message.go](../../core/tensor_message.go)); the event structs in [core/events.go](../../core/events.go); the six sentinel errors in [core/errors.go](../../core/errors.go).
- **Internal structure:** `ClientEndpoint.Send` increments an atomic per-endpoint sequence, fills a `protocol.Header` (timestamp formatted RFC 3339 with nanoseconds, `PayloadFormat` always JSON), sets `FlagHMAC` and signs `SignableBytes`. `ServerEndpoint.Receive` verifies the MAC, decodes the header, runs `replay.Tracker.Check` on the sequence and, once a peer is bound, `ValidateIdentity`; capability is checked by the caller with `ValidateCapability`. `MsgTypeToByte` and `msgTypeFromByte` hold the one-byte wire codes. The router keeps a `map[MessageType]HandlerFunc` under a read-write lock; batch dispatch orders by priority using a `container/heap` queue that keeps arrival order within one priority.
- **Dependencies:** `protocol`, `security/integrity`, `security/replay`, `transport` (standard library otherwise).
- **Tests:** 39 in 8 files, including [core/endpoint_identity_test.go](../../core/endpoint_identity_test.go), [core/endpoint_deadline_test.go](../../core/endpoint_deadline_test.go), [core/router_identity_test.go](../../core/router_identity_test.go), [core/tensor_message_test.go](../../core/tensor_message_test.go) and benchmarks in [core/benchmark_test.go](../../core/benchmark_test.go).

```mermaid
flowchart LR
    MSG["Message"] --> CE["ClientEndpoint.Send"]
    CE --> HDR["protocol.Header (JSON)"]
    CE --> SIG["integrity.Sign"]
    SIG --> FR["protocol.Frame"]
    FR --> CONN["transport.Connection"]
    CONN --> SE["ServerEndpoint.Receive"]
    SE --> VER["verifyFrameIntegrity"]
    VER --> RP["replay.Tracker.Check"]
    RP --> ID["AuthenticatedPeer.ValidateIdentity"]
    ID --> RT["Router.DispatchFor"]
    RT --> H["HandlerFunc"]
```

### 2. protocol: wire frame, header, codec, tensor descriptors

- **Path:** [protocol/](../../protocol/frame.go) (6 source files).
- **Responsibility:** the byte layout that is the current EC10 schema reference (contract index `current_schema_ref` "eIPC protocol/*.go"), the JSON header, the codec abstraction, and the zero-copy tensor descriptor with its registry and message binding.
- **Public interface:** `Frame`, `Frame.Encode`, `Decode`, `Frame.SignableBytes`, constants `MagicBytes` (0x45495043), `MaxFrameSize` (1 MiB), `MACSize` (32), `ProtocolVersion` (1), `FrameFixedSize` (16), flags `FlagHMAC`, `FlagCompress`, `FlagEncrypted`, errors `ErrBadMagic`, `ErrBadVersion`, `ErrFrameTooLarge` ([protocol/frame.go](../../protocol/frame.go)); `Header` ([protocol/header.go](../../protocol/header.go)); `Codec`, `JSONCodec`, `DefaultCodec` ([protocol/codec.go](../../protocol/codec.go)); `TensorDtype` (`TensorF32` 0 … `TensorQ8_0` 7), `TensorDescriptor`, `Validate`, `Encode`, `DecodeTensor`, bounds `MaxTensorDims` 8, `MaxTensorShmNameLen` 256, `MaxTensorCaps` 32, `MaxTensorCapLen` 128, `MaxTensorDigestLen` 128, nine `ErrTensor*` errors ([protocol/tensor.go](../../protocol/tensor.go)); `TensorDescriptor.MessagePayload`, `TensorFromPayload`, `ErrTensorNoCapability`, `ErrTensorCapabilityMismatch` ([protocol/tensor_message.go](../../protocol/tensor_message.go)); `TensorRegistry`, `NewTensorRegistry`, `Register`, `Deregister`, `Spans` ([protocol/tensor_registry.go](../../protocol/tensor_registry.go)).
- **Internal structure:** `Encode` and `Decode` write and read the 16-byte big-endian preamble, then header, payload and the MAC when `FlagHMAC` is set; `SignableBytes` is preamble plus header plus payload. The tensor descriptor encodes shape and strides as `int64`, strings with a 16-bit length, and is validated for dtype, dimension count, stride/size consistency, alignment and `sha256:` digest format before use. The registry keeps live spans per shared-memory name and refuses intersecting half-open spans; the binding requires the message capability to be one of the descriptor's claims.
- **Dependencies:** none inside the repository (standard library only).
- **Tests:** 25, including fuzz targets `FuzzFrameDecode` and `FuzzTensorDescriptor` ([protocol/fuzz_test.go](../../protocol/fuzz_test.go)), property tests ([protocol/tensor_property_test.go](../../protocol/tensor_property_test.go), [protocol/tensor_registry_property_test.go](../../protocol/tensor_registry_property_test.go)) and benchmarks ([protocol/benchmark_test.go](../../protocol/benchmark_test.go)).

```mermaid
flowchart TB
    subgraph frame["Frame v1"]
        PRE["preamble 16 B: magic, version, msg_type, flags, header_len, payload_len"]
        HJ["header: JSON Header"]
        PL["payload: JSON event or tensor descriptor"]
        MAC["mac 32 B (FlagHMAC)"]
        PRE --> HJ --> PL --> MAC
    end
    TD["TensorDescriptor"] -- "MessagePayload" --> PL
    TD -- "Register" --> TR["TensorRegistry (per shm name)"]
    PL -- "TensorFromPayload (capability must match a claim)" --> TD2["TensorDescriptor (consumer)"]
```

### 3. transport: pluggable transports

- **Path:** [transport/](../../transport/transport.go) with four sub-packages.
- **Responsibility:** move `protocol.Frame` values between two ends. The abstraction is in [transport/transport.go](../../transport/transport.go); stream transports share `ConnWrapper`.

| Package | Public interface | Internal structure | Tests |
| --- | --- | --- | --- |
| `transport` | `Transport`, `Connection`, `ConnWrapper`, `NewConnWrapper` | `Send` encodes into a buffer, writes a 4-byte big-endian length, then the frame; `Receive` rejects lengths above `maxEncodedFrameSize` (16 + 1 MiB + 32) before reading | 3 ([transport/conn_wrapper_test.go](../../transport/conn_wrapper_test.go)) |
| `transport/tcp` | `New`, `WithTLS`, `WithTLSConfig`, `TLSEnabled`, `Listen`, `Dial`, `Accept`, `Close`, `Addr`, `SetupTLSFromEnv`, `SetupClientTLSFromEnv`; `GenerateSelfSignedCert`, `LoadTLSConfig`, `LoadClientTLSConfig`, `AutoTLSConfig` | `net.Listen("tcp")` or `tls.Listen`; TLS configs set `MinVersion` TLS 1.2 and require client certificates when a CA file is given ([transport/tcp/tls_config.go](../../transport/tcp/tls_config.go)); cert and key variables must be set together | 28 ([transport/tcp/tcp_test.go](../../transport/tcp/tcp_test.go), [transport/tcp/tcp_tls_test.go](../../transport/tcp/tcp_tls_test.go), [transport/tcp/tls_config_test.go](../../transport/tcp/tls_config_test.go)) |
| `transport/unix` | `New`, `Listen`, `Dial`, `Accept`, `Close`, `Addr` | `net.Listen("unix")`; wraps each connection in `ConnWrapper` | 5 ([transport/unix/unix_test.go](../../transport/unix/unix_test.go)) |
| `transport/shm` | `Config`, `NewRingBuffer`, `RingBuffer.Write`, `Read`, `Len`, `Name`, `SetHMACKey`, `NewConnection`, `Connection` | Mutex-guarded slot ring (default 256 slots, 64 KiB, at most 8 KiB per slot) with atomic head and tail; a full ring returns a back-pressure error; `SetReadDeadline` is accepted and ignored. A comment names `shm_linux.go` and `shm_windows.go`, which are not in the tree | 6 ([transport/shm/shm_test.go](../../transport/shm/shm_test.go)) |
| `transport/windows` | `New`, `Listen`, `Dial`, `Accept`, `Close`, `Addr` | TCP `host:port` behind a pipe-style API | None (no `*_test.go` in `transport/windows/`) |

- **Dependencies:** `protocol`; `transport/*` depend on `transport`.

```mermaid
flowchart LR
    IF["transport.Transport / Connection"] --> TCP["tcp (TLS, mTLS)"]
    IF --> UNIX["unix"]
    IF --> WIN["windows (TCP host:port)"]
    IF --> SHM["shm (in-process ring)"]
    TCP --> CW["ConnWrapper: 4-byte length prefix"]
    UNIX --> CW
    WIN --> CW
    SHM -. "direct slot copy" .-> SHM
```

### 4. security: authentication and protection helpers

- **Path:** [security/](../../security/auth/identity.go) with six independent packages.
- **Responsibility:** the controls the endpoints and the reference server use, plus two helpers that no package in the repository imports yet.

| Package | Public interface | Internal structure | Imported by | Tests |
| --- | --- | --- | --- | --- |
| `security/auth` | `PeerIdentity`, `IsExpired`, `BoundPeer`, `Challenge`, `Authenticator`, `NewAuthenticator(sharedSecret, knownServices)`, `SetSessionTTL`, `SetChallengeTTL`, `SetAllowLegacyAuth`, `CreateChallenge`, `VerifyResponse`, `Authenticate`, `ValidateSession`, `SharedSecret`, `RevokeSession`, `CleanupExpired`, `ActiveSessionCount`, `DefaultChallengeTTL` | Known-service table maps service ID to capabilities; one pending challenge per service; random nonce and session token; the legacy `Authenticate` path is refused unless `SetAllowLegacyAuth(true)` | `cmd/eipc-server` | 13 ([security/auth/identity_test.go](../../security/auth/identity_test.go), [security/auth/identity_binding_test.go](../../security/auth/identity_binding_test.go), [security/auth/auth_smoke_test.go](../../security/auth/auth_smoke_test.go)) |
| `security/capability` | `Checker`, `NewChecker(allowlist)`, `Check`, `Grant`, `Revoke` | Map from capability to allowed actions under a lock | `cmd/eipc-server` | 7 |
| `security/integrity` | `Sign`, `Verify` | HMAC-SHA256 with `hmac.Equal` | `core` | 9, including `FuzzHMACVerify` |
| `security/replay` | `Tracker`, `NewTracker`, `Check`, `Reset`, `ErrReplay` | Highest-seen sequence plus a set of seen values inside the window (default 128); sequence 0 is refused | `core` | 9 |
| `security/encryption` | `Encrypt`, `Decrypt`, `KeySize` 32, `NonceSize` 12, `ErrInvalidKeySize`, `ErrCiphertextTooShort` | AES-256-GCM, nonce prepended | none | 9 |
| `security/keyring` | `KeyEntry`, `Keyring`, `New`, `Generate`, `Store`, `Lookup`, `Revoke`, `Delete`, `Rotate`, `ListActive`, `Cleanup` | In-memory map with expiry and revocation flags | none | 10 |

- **Dependencies:** `security/auth` and `security/capability` import `core`; the others use the standard library only.

```mermaid
flowchart LR
    AUTH["auth: challenge, session"] --> PEER["core.AuthenticatedPeer"]
    CAP["capability: allowlist"] --> SRVLOOP["eipc-server loop"]
    INT["integrity: HMAC"] --> EP["core endpoints"]
    RPL["replay: window"] --> EP
    ENC["encryption: AES-GCM"] -.-> NONE["no importer in repo"]
    KR["keyring"] -.-> NONE
```

### 5. services: in-process services

- **Path:** [services/](../../services/broker/broker.go) with five packages. All state is in memory; none runs as its own process. Whether each stays in eIPC or moves to eSec or eDB is EI21.

| Package | Public interface | Internal structure | Design owner (target) | Tests |
| --- | --- | --- | --- | --- |
| `services/broker` | `Subscriber`, `Broker`, `NewBroker(reg, auditLogger)`, `Subscribe`, `Unsubscribe`, `AddRoute`, `RemoveRoute`, `Route`, `RouteFor`, `Fanout`, `FanoutFor`, `Subscribers`, `RouteResult` | Routes map message type to target service IDs; delivery sorted by subscriber priority; each delivery writes an audit entry ("delivered" or "failed") when a logger is set | Catalog "eIPC and broker"; MQTT broker is Mosquitto | 10 |
| `services/registry` | `ServiceInfo` (`ServiceID`, `Capabilities`, `Versions`, `MessageTypes`, `Priority`), `Registry`, `NewRegistry`, `Register`, `Deregister`, `Lookup`, `List`, `FindByCapability` | Map by service ID under a read-write lock; `Register` replaces an existing entry | G12, A12 (eIPC registry) | 11 |
| `services/health` | `PeerStatus`, `Service`, `NewService(interval, timeout)`, `RecordHeartbeat`, `RecordHeartbeatFor`, `IsAlive`, `AllPeers`, `LivePeers`, `Interval` | Last-seen time per service; alive when seen within the timeout (default 15 s) | eos operational health, eObserve (catalog "Observability") | 12 |
| `services/policy` | `ActionClass` (`ActionSafe`, `ActionControlled`, `ActionRestricted`), `Verdict` (`VerdictAllow`, `VerdictDeny`, `VerdictConfirm`), `Rule`, `Request`, `Result`, `Engine`, `NewEngine(defaultDeny, auditLogger)`, `AddRule`, `RemoveRule`, `Evaluate`, `EvaluateMessage`, `ListRules`, `SetDefaultDeny`, `LoadSafeDefaults` | Map from action to rule; default-deny is a constructor option; `LoadSafeDefaults` adds rules for UI, device, actuator, firmware and policy action names | eSec policy (Z1, ADR-207 clause 3) | 10 |
| `services/audit` | `Logger`, `Entry`, `FileLogger`, `NewFileLogger(path)`, `Log`, `Close` | JSON line per entry; empty path means stdout; files opened append-only with mode 0600 | eSec `auditd` (Z1, flow F17) | 6 |

```mermaid
flowchart TB
    BRK["broker"] --> REG["registry"]
    BRK --> AUD["audit"]
    POL["policy"] --> AUD
    HLT["health"] --> PEER["core.AuthenticatedPeer"]
    BRK --> PEER
    REG --> CORE["core types"]
    AUD -. "target: eos-auditd Z1 (EI21)" .-> Z1["eSec"]
    POL -. "target: eos-trustd Z1 (EI21)" .-> Z1
    REG -. "G12: instance, version, staleness" .-> G12["register G12, A12"]
```

### 6. config: environment configuration

- **Path:** [config/config.go](../../config/config.go).
- **Responsibility:** read keys and limits from the environment and key files.
- **Public interface:** `MinHMACKeyLength` (32), `LoadHMACKey`, `LoadHMACKeyForService`, `LoadHMACKeys`, `LoadSessionTTL` (default 1 h), `LoadMaxConnections`, `LoadListenAddr` (default `127.0.0.1:9090`), `TLSEnabled`.
- **Internal structure:** `LoadHMACKey` tries `EIPC_HMAC_KEY`, then `EIPC_KEY_FILE`; `LoadHMACKeyForService` tries `EIPC_HMAC_KEY_<SERVICE>`, `EIPC_KEY_FILE_<SERVICE>`, then the global key; service names are restricted to letters, digits, `.`, `-` and `_` and upper-cased into the suffix. Every key is checked against `MinHMACKeyLength`.
- **Dependencies:** standard library.
- **Tests:** 28 ([config/config_test.go](../../config/config_test.go)).

### 7. cmd: binaries

| Binary | Entry and flags | Internal structure | Imports | Tests |
| --- | --- | --- | --- | --- |
| `eipc-server` | `main`; optional first argument is the listen address | Builds an `auth.Authenticator` with five example services (`nia.min`, `nia.framework`, `ail.min.agent`, `ail.framework`, `ebot.client`), a `capability.Checker` with five capabilities, an audit logger on stdout, a health service (5 s, 15 s), a registry with two entries, and router handlers for `intent`, `heartbeat`, `chat` and `complete`; accepts TCP connections under an `EIPC_MAX_CONNECTIONS` semaphore and runs `handleConnection` per connection (handshake, then receive loop) | `config`, `core`, `protocol`, `security/auth`, `security/capability`, `services/audit`, `services/health`, `services/registry`, `transport`, `transport/tcp` | None |
| `eipc-client` | `main`; optional first argument is the server address | Uses `SetupClientTLSFromEnv`, runs the handshake as `nia.min`, then sends an `intent` and a `heartbeat` message | `config`, `core`, `protocol`, `transport/tcp` | 2 ([cmd/eipc-client/main_test.go](../../cmd/eipc-client/main_test.go)) |
| `eipc-cli` | `send`, `listen`, `ping`, each with `--addr` (default from `EIPC_LISTEN_ADDR`) | One `flag.FlagSet` per command; dials TCP and uses a `ClientEndpoint` with the key from `config.LoadHMACKey` | `config`, `core`, `protocol`, `transport/tcp` | 1 ([cmd/eipc-cli/main_test.go](../../cmd/eipc-cli/main_test.go)) |

```mermaid
flowchart TB
    MAIN["eipc-server main"] --> CFG["config: key, TTL, max conns, addr"]
    MAIN --> AUTHN["auth.NewAuthenticator (5 example services)"]
    MAIN --> CAPC["capability.NewChecker (5 capabilities)"]
    MAIN --> AUDL["audit.NewFileLogger(stdout)"]
    MAIN --> HS["health.NewService(5s, 15s)"]
    MAIN --> RG["registry: eipc-server, ebot.client"]
    MAIN --> RT["router: intent, heartbeat, chat, complete"]
    MAIN --> TCPT["tcp.New + SetupTLSFromEnv + Listen"]
    TCPT --> LOOP["accept loop with connection semaphore"]
    LOOP --> HC["handleConnection: handshake then receive loop"]
```

### 8. sdk/c: C SDK

- **Path:** [sdk/c/](../../sdk/c/CMakeLists.txt): 8 sources and 4 headers.
- **Responsibility:** a separate C11 implementation of wire format v1 for C clients and servers (README: "C/embedded-adjacent clients").
- **Public interface:** frame `eipc_frame_encode`, `eipc_frame_decode`, `eipc_frame_signable_bytes`; HMAC `eipc_hmac_sign`, `eipc_hmac_verify`; JSON `eipc_header_to_json`/`_from_json`, `eipc_intent_*`, `eipc_ack_*`, `eipc_tool_request_to_json`, `eipc_heartbeat_to_json`, `eipc_chat_request_*`, `eipc_chat_response_*`; transport `eipc_transport_connect`, `_listen`, `_accept`, `_send_frame`, `_recv_frame`, `_close`; client `eipc_client_init`, `_connect`, `_send_intent`, `_send_tool_request`, `_send_heartbeat`, `_send_chat`, `_send_complete`, `_receive`, `_close`; server `eipc_server_init`, `_listen`, `_accept`, `_receive`, `_send_ack`, `_send_message`, `eipc_conn_close`, `eipc_server_close`; utilities `eipc_timestamp_now`, `eipc_generate_request_id` ([sdk/c/include/eipc.h](../../sdk/c/include/eipc.h)); easy layer `eipc_easy_connect`, `_send_*`, `_receive`, `_recv_ack`, `_listen`, `_accept`, `_recv_intent`, `_recv_chat`, `_send_ack`, `_send_chat_response`, `_close`, `_close_server`, `eipc_easy_client_stats`, `eipc_easy_server_stats` ([sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h)); status enum `eipc_status_t` ([sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h)).
- **Internal structure:** fixed-size structs (`eipc_frame_t` holds a 1,024-byte header and a 4,096-byte payload, `EIPC_MAX_HEADER` and `EIPC_MAX_PAYLOAD`), while the receive ceiling `EIPC_MAX_WIRE_FRAME` matches the Go ceiling; an in-tree SHA-256 ([sdk/c/src/eipc_sha256.c](../../sdk/c/src/eipc_sha256.c)); a hand-written JSON reader and writer ([sdk/c/src/eipc_json.c](../../sdk/c/src/eipc_json.c)); BSD sockets or Winsock. Install rules export `eipcTargets` with version 1.0.0.
- **Parity with Go:** the header defines nine message-type bytes (`i`, `f`, `t`, `a`, `p`, `h`, `u`, `c`, `C`) of the twelve in [core/endpoint.go](../../core/endpoint.go); the handshake types `auth` (`A`), `challenge` (`H`) and `auth_response` (`R`) and the `FlagEncrypted` bit have no C constant, and `eipc.h` has no handshake function. There is no C equivalent of the services, the tensor descriptor or the Go TLS support.
- **Dependencies:** C library; `ws2_32` on Windows.
- **Tests:** six CTest executables, `test_hmac`, `test_frame`, `test_transport`, `test_chat_json`, `test_eipc_easy`, `test_timestamp` ([sdk/c/tests/CMakeLists.txt](../../sdk/c/tests/CMakeLists.txt)); `assert()`-based, so they need a Debug build.

```mermaid
flowchart TB
    EASY["eipc_easy (eipc_easy.c)"] --> CLIENT["eipc_client.c"]
    EASY --> SERVER["eipc_server.c"]
    CLIENT --> TRANS["eipc_transport.c (sockets)"]
    SERVER --> TRANS
    CLIENT --> JSON["eipc_json.c"]
    SERVER --> JSON
    TRANS --> FRAME["eipc_frame.c"]
    FRAME --> HMAC["eipc_hmac.c"]
    HMAC --> SHA["eipc_sha256.c (in-tree)"]
```

### 9. examples

- **Path:** [examples/hello-eipc/](../../examples/hello-eipc/README.md) with [server/main.go](../../examples/hello-eipc/server/main.go) and [client/main.go](../../examples/hello-eipc/client/main.go).
- **Responsibility:** the smallest TCP server and client on `127.0.0.1:9090`, using a built-in demonstration key.
- **Public interface:** `go run ./server/` and `go run ./client/` from the example directory.
- **Dependencies:** `core`, `protocol`, `transport/tcp`.
- **Tests:** none; `go vet ./...` and `gofmt` in the `test` job of [ci.yml](../../.github/workflows/ci.yml) cover the files.

### 10. tests: repository-level suites

- **Path:** [tests/](../../tests/integration_test.go).
- **Responsibility:** end-to-end checks over real TCP connections that package tests do not cover.
- **Go suites:** 18 tests in [tests/integration_test.go](../../tests/integration_test.go) (challenge-response, wrong secret, unknown service, capability enforcement, session TTL, chat and complete types, an ebot-to-eAI chat flow), [tests/security_test.go](../../tests/security_test.go) (TLS auto-certificate, wrong secret, capability violation, connection limit, session TTL expiry, legacy authentication refused by default, missing key) and [tests/stress_test.go](../../tests/stress_test.go) (512 KiB payload, 10 concurrent clients, ordering of 50 messages); helper [tests/auth_helper_test.go](../../tests/auth_helper_test.go).
- **Python scripts:** [tests/unit/test_unit_core.py](../../tests/unit/test_unit_core.py) (17 tests of Python `queue` and `struct` behaviour) and one test each in [tests/functional/](../../tests/functional/test_functional_e2e.py), [tests/performance/](../../tests/performance/test_performance_benchmarks.py) and [tests/simulation/](../../tests/simulation/test_emulation_simulation.py). They do not import or run eIPC code ([README.md](../../README.md), "Test"), and no workflow runs them.
- **Absent:** no test named for the flow-matrix forbidden flows F28 to F34, no Go-C interoperability test, no test of `cmd/eipc-server` itself.

### 11. .github: CI and repository automation

- **Path:** [.github/](../../.github/workflows/ci.yml): 15 workflow files, [.github/dependabot.yml](../../.github/dependabot.yml) (weekly `github-actions` and `gomod`) and [.github/PULL_REQUEST_TEMPLATE.md](../../.github/PULL_REQUEST_TEMPLATE.md).
- **Responsibility:** build, test, scan, release and publish. Every job is listed in [EXECUTION-FLOW.md](EXECUTION-FLOW.md#build-test-and-release-flow).
- **Interface:** triggers (push, pull request, tag, schedule, dispatch) and artefacts (`eipc-binaries`, release archives, SBOMs, signature bundles, EoSim validation artefacts).
- **Dependencies:** GitHub-hosted runners, third-party actions pinned by major-version tag, one organisation reusable workflow pinned by commit ([DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md)).
- **Tests:** not applicable; the workflow guard of the organisation is not called ([eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101)).

### 12. Build and packaging files

| File | Role | Notes |
| --- | --- | --- |
| [Makefile](../../Makefile) | `build`, `build-all`, `build-linux`, `build-darwin`, `build-windows`, `build-cli`, `test`, `bench`, `vet`, `fmt`, `lint`, `clean`, `release-binaries` | `VERSION ?= 0.2.0`; `LDFLAGS` sets `-X main.version`, a symbol no `cmd/` package declares (`rg -n "var version" cmd/` finds nothing); `lint` only runs `vet` |
| [Dockerfile](../../Dockerfile) | Three stages: `builder` (Ubuntu 22.04, CMake, cross compilers, QEMU), `test-runner` (pytest), `production` | Configures a CMake tree at the root, where no `CMakeLists.txt` exists, with failures suppressed; no workflow uses it |
| [Doxyfile](../../Doxyfile) | API documentation from `core protocol security transport services cmd sdk/c/include sdk/c/src` into `docs/api` | `PROJECT_NUMBER = 0.1.0`; no workflow runs Doxygen |
| [mkdocs.yml](../../mkdocs.yml) | MkDocs site for `docs/` at `https://embeddedos-org.github.io/eIPC/` | No workflow builds it |
| [run_all_tests.py](../../run_all_tests.py) | Runs pytest on the four Python directories | Prints "production-ready tests"; the scripts do not exercise eIPC |
| [codecov.yml](../../codecov.yml), [.coveragerc](../../.coveragerc) | Coverage targets | No workflow measures or uploads coverage |

### 13. docs: documentation collection

- **Path:** [docs/](../architecture.md).
- **Parts:** design notes ([docs/architecture.md](../architecture.md), [docs/security-model.md](../security-model.md), [docs/key-management.md](../key-management.md), [docs/use-cases.md](../use-cases.md), [docs/performance.md](../performance.md), [docs/benchmarks.md](../benchmarks.md), [docs/tool-registration-allowlist.md](../tool-registration-allowlist.md), [docs/mcp-attack-classes-ipc.md](../mcp-attack-classes-ipc.md)); the tensor track ([docs/track1/](../track1/tensor-transport.md)); [docs/api-reference.md](../api-reference.md); a book with bibliography and images ([docs/book/book.md](../book/book.md), built by `book-build.yml`); compliance and QMS documents (`docs/compliance/`, `docs/qms/`); [docs/manifest.json](../manifest.json); a six-page wiki snapshot (`docs/wiki/`); a static product page (`docs/site/`, published by `deploy-pages.yml`); screenshots (`docs/screenshots/`) and a video (`docs/videos/eipc_marketing.mp4`, built by `video-build.yml`).
- **Reconciliation:** each design document has a verdict in [README.md](README.md#in-repository-design-documents-and-local-adrs).
- **Design placement:** the design has no place for a per-repository product page or video; the organisation portals are listed under EI30 for zone placement. No gap is raised for that.

### 14. promo: promotional media

- **Path:** [promo/](../../promo/promo_scene.py): a Manim scene ([promo/promo_scene.py](../../promo/promo_scene.py)) and a narration generator using `edge_tts` and `mutagen` ([promo/generate_audio.py](../../promo/generate_audio.py)).
- **Responsibility:** produce the promo video. Its Python dependencies are not pinned in the repository. It is outside every runtime and build flow of the design; no placement is needed.

### 15. Agent scaffolding and process documents

- **Paths:** [.ai/](../../.ai/architect.md) (ten role briefs), [AGENTS.md](../../AGENTS.md), [CLAUDE.md](../../CLAUDE.md), [MEMORY.md](../../MEMORY.md), [HANDOFF.md](../../HANDOFF.md), [ORCHESTRATION.md](../../ORCHESTRATION.md), [MODES.md](../../MODES.md), [TASKS.md](../../TASKS.md), [VERIFY.md](../../VERIFY.md), [QUALITY.md](../../QUALITY.md), [TESTING.md](../../TESTING.md), [SECURITY-STANDARDS.md](../../SECURITY-STANDARDS.md), [llms.txt](../../llms.txt), [llms-full.txt](../../llms-full.txt).
- **Responsibility:** working rules for coding agents (marked "generated: eos-ai-scaffold") and an LLM-facing index. `MEMORY.md` is the only decision log and has no entries. `VERIFY.md` defines `PASS` as "the check ran and succeeded; the output was seen", which is consistent with ADR-208.
- **Design placement:** none needed. The `llms.txt` claim of "per-tenant isolation" is reconciled in [README.md](README.md#in-repository-design-documents-and-local-adrs).

### 16. Repository metadata and governance files

- **Paths:** [LICENSE](../../LICENSE) (MIT), [NOTICE](../../NOTICE), [.reuse/dep5](../../.reuse/dep5), [CITATION.cff](../../CITATION.cff) (`version: "3.0.0"`, `date-released: "2026-05-13"`), [CODEOWNERS](../../CODEOWNERS), [SECURITY.md](../../SECURITY.md), [CONTRIBUTING.md](../../CONTRIBUTING.md), [CODE_OF_CONDUCT.md](../../CODE_OF_CONDUCT.md), [CHANGELOG.md](../../CHANGELOG.md), [README.md](../../README.md), [.gitattributes](../../.gitattributes), [.gitignore](../../.gitignore).
- **Responsibility:** licence, citation, review rule, disclosure route and history. Version fields disagree with each other and with the tags (EI35).

## Extension points

| Extension point | Mechanism | Path |
| --- | --- | --- |
| New transport | Implement `transport.Transport` and `transport.Connection` | [transport/transport.go](../../transport/transport.go) |
| New payload encoding | Implement `protocol.Codec`; the header carries a `payload_format` byte (`PayloadMsgPack` is defined, no codec is implemented) | [protocol/codec.go](../../protocol/codec.go), [core/types.go](../../core/types.go) |
| New message type | Add a `MessageType` and its wire byte in both Go and C | [core/types.go](../../core/types.go), [core/endpoint.go](../../core/endpoint.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) |
| New handler | `Router.Handle(type, fn)` | [core/router.go](../../core/router.go) |
| Audit sink | Implement `audit.Logger` | [services/audit/audit.go](../../services/audit/audit.go) |
| Policy rules | `Engine.AddRule` / `RemoveRule` | [services/policy/policy.go](../../services/policy/policy.go) |
| Tensor data types | Add a `TensorDtype` value that mirrors an eAI `eai_dtype_t` value and its `dtypeBytes` size | [protocol/tensor.go](../../protocol/tensor.go) |
| Routing header | `Header.Route` exists in the header; no endpoint sets it | [protocol/header.go](../../protocol/header.go) |

## Current state

- The Go library and the C SDK are two separate implementations of wire format v1. The C header states that frame flags, message-type bytes and priority lanes match the Go values ([sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h)); the C SDK implements a subset of the Go package set (framing, HMAC, JSON payloads, socket transport, client, server, easy layer), without the handshake message types.
- No test builds the Go and C implementations together and exchanges frames between them; Go tests run in the `test` job and C tests in the `c-tests` job of [ci.yml](../../.github/workflows/ci.yml), separately.
- The five services are in-memory, in-process components; none runs as its own process.
- The policy engine ships a default rule set (`LoadSafeDefaults`) whose action classes name device-write, actuator, firmware-update and policy-modify actions ([services/policy/policy.go](../../services/policy/policy.go)), and the reference server's example capability table names device and system actions ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- The registry is a local table: it records versions per service but has no instance address, no entry age and no wire message for lookup ([services/registry/registry.go](../../services/registry/registry.go)). The design's G12 and A12 ask for instance and protocol-version resolution, peer authentication and stale-entry handling.

## Target state (v10.2.1)

- **Service boundary decision (EI21, EI09).** Each of broker, registry, health, policy and audit is recorded as "stays transport-local in eIPC" or "moves to eSec or eDB"; components that move are moved with tests. The target owners are eSec for policy, identity and audit (Z1, `eos-trustd` and `eos-auditd`) and eDB for events and provenance (ADR-207 clause 3; `architecture.md` §5.1).
- **Registry meets G12 and A12** if it stays in eIPC: resolve a service instance and protocol version, authenticate the peer, handle stale entries, and never treat discovery as authentication (capability register G12, A12, CP01).
- **No physical control authority.** Transport-level capabilities do not grant physical control (`architecture.md` §2; ADR-207 clause 2; flow F28). Any action-class policy that names actuators or updates is either removed from eIPC or delegated to the eSec policy owner.
- **One framing definition for two languages.** Go and C stay byte-compatible on wire format v1, proven by shared vectors or an interoperability test (adoption map: C SDK parity; ADR-203 clause 3: generated bindings are derived, never parallel normative schemas; V1039).
- **`eipc-server` labelled a demo** (adoption map; `architecture.md` §5.1).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| Broker, registry, health, policy and audit have no recorded boundary decision | [services/](../../services/broker/broker.go) holds all five; no decision record in the repository | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)); EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Policy authority overlaps the eSec target: eIPC defines action classes and verdicts for actuator, firmware-update and policy-modify actions | [services/policy/policy.go](../../services/policy/policy.go) `LoadSafeDefaults`; [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) capability table; ADR-207 clauses 2 and 3 | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)) |
| C SDK parity and Go-C interoperability are not tested; the C SDK lacks the three handshake message types | No test or CI job builds both implementations together; [sdk/c/tests/CMakeLists.txt](../../sdk/c/tests/CMakeLists.txt) registers C-only tests; [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) defines 9 of 12 type bytes | [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) (adoption action "C SDK parity") |
| Two hand-maintained definitions of message types, flags and priorities (Go and C) instead of one normative schema with derived bindings | [core/types.go](../../core/types.go), [core/endpoint.go](../../core/endpoint.go), [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h); ADR-203 clause 3 | EI02 ([embeddedos-stack#67](https://github.com/embeddedos-org/embeddedos-stack/issues/67)) |
| Health service tracks heartbeat liveness only; the design's health states distinguish process alive, service ready, stream fresh and workflow healthy | [services/health/health.go](../../services/health/health.go) (`PeerStatus`, `IsAlive`); end-to-end flow stage 10 outputs | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)) |
| IPC service registry (register G12, A12; aggregates S2-11, S2-20) has no instance or address field, no stale-entry handling and no wire lookup, and no backlog item carries these register entries | [services/registry/registry.go](../../services/registry/registry.go) `ServiceInfo`; capability register G12, A12 acceptance; no G12 or A12 in `backlog/ecosystem-backlog.yaml` | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| `transport/windows` has no tests | No `*_test.go` under [transport/windows/](../../transport/windows/pipe.go) | [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) (test coverage parity, adoption action) |
| No per-path owners or backup owner | [CODEOWNERS](../../CODEOWNERS) has one `*` rule; named owners and backups are open decision OD-7 | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
