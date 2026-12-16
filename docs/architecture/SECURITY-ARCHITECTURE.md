# eIPC: security architecture

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

This file lists assets, trust boundaries, the controls that exist (with paths) and the controls the organisation design requires. It makes no claim that the controls are sufficient, and no compliance or certification claim. The repository README states that eIPC should not be relied on as the only security boundary in production systems ([README.md](../../README.md), "Status").

## Assets

| Asset | Where it lives |
| --- | --- |
| Shared HMAC secret and per-service HMAC keys | Process memory, loaded from `EIPC_HMAC_KEY`, `EIPC_KEY_FILE` or per-service variants ([config/config.go](../../config/config.go)) |
| TLS certificates and private keys | Files named by `EIPC_TLS_CERT`, `EIPC_TLS_KEY`, `EIPC_TLS_CA` ([transport/tcp/tcp.go](../../transport/tcp/tcp.go), [transport/tcp/tls_config.go](../../transport/tcp/tls_config.go)) |
| Session tokens and capability grants | Authenticator memory ([security/auth/identity.go](../../security/auth/identity.go)); bound to a connection as `AuthenticatedPeer` ([core/identity.go](../../core/identity.go)) |
| Message contents (intents, tool requests, chat prompts, tensor descriptors) | In transit between peers; not persisted by eIPC |
| Tensor spans named by descriptors | Shared-memory segments owned by the producer; eIPC holds only the descriptor and the registry bookkeeping ([protocol/tensor_registry.go](../../protocol/tensor_registry.go)) |
| Audit trail | JSON lines on stdout or a file ([services/audit/audit.go](../../services/audit/audit.go)) |
| Release artifacts, checksums, SBOMs and signatures | GitHub releases produced by [release.yml](../../.github/workflows/release.yml) |
| Source and workflow definitions | This repository; review rule in [CODEOWNERS](../../CODEOWNERS) |

## Trust boundaries and zones (ADR-207)

ADR-207 keeps seven trust zones Z0 to Z6. The design places the optional `eipc-server` unit in Z2 (`architecture.md` §5.1). The organisation runtime diagram (`diagrams/06-runtime.mmd`) and the baseline daemon-readiness diagram (`baseline/diagrams/04-daemon-readiness.mmd`) do not show eIPC; `diagrams/04-hardware-authorization.mmd` places no eIPC role. The zone column below is therefore derived from the design text, not from a diagram node.

| Zone | eIPC presence | Basis |
| --- | --- | --- |
| Z0 device controller | None. eIPC has no Z0 authority; physical control permission does not come from transport alone | `architecture.md` §2; ADR-207 clause 2 |
| Z1 identity, policy, keys, audit (eSec target) | None today; `eos-trustd` and `eos-auditd` are not implemented (EI19). eIPC's own authenticator, policy engine and audit logger overlap this zone's role (EI21) | ADR-207 clauses 3 and 8 |
| Z2 local services | Optional `eipc-server` unit; embedding services that use the library; candidate carrier for flows F06, F07, F08 | `architecture.md` §5.1, §5.2 |
| Z3 model workers, apps, agents | Peers that connect over eIPC; consumers of tensor descriptors (flow F04, flow F14) | Flow matrix |
| Z4 maintenance | None; eIPC must not carry activation or slot writes (flow F30) | Flow matrix |
| Z5 engineering and CI | Build, test, release and signing workflows of this repository | ADR-205 |
| Z6 site or fleet | None placed; the cross-host TCP/TLS transport has no zone yet (EI30) | Backlog EI30 |

| Boundary | Description |
| --- | --- |
| Process to process | Each peer is a separate process and exchanges frames through an endpoint ([core/endpoint.go](../../core/endpoint.go)). Per ADR-207 clause 10, a process boundary alone is not isolation evidence |
| Transport | Unix domain socket, loopback TCP (default listen address `127.0.0.1:9090`, [config/config.go](../../config/config.go)), or TCP with TLS or mutual TLS ([transport/tcp/tls_config.go](../../transport/tcp/tls_config.go)) |
| Tensor handle | Only the descriptor crosses the boundary; the consumer is expected to map the named span ([docs/track1/tensor-transport.md](../track1/tensor-transport.md) §4); cross-process mapping is not implemented in this repository |
| Engineering and release | CI and release run in GitHub Actions (Z5) and publish artifacts consumed by embeddedos-stack and others |

```mermaid
flowchart LR
    subgraph Z3["Z3 model workers, apps, agents"]
        P3["peer process"]
        MW["model worker (tensor descriptor consumer)"]
    end
    subgraph Z2["Z2 local services"]
        SRV["eipc-server or embedding service"]
        SVC["broker, registry, health, policy, audit (in-process)"]
    end
    subgraph Z1["Z1 identity, policy, keys, audit (eSec target)"]
        TRUST["eos-trustd / eos-auditd (not implemented)"]
    end
    subgraph Z0["Z0 device controller"]
        CTRL["controller rechecks mode, bounds, epoch, deadline; no eIPC path to actuators (ADR-207)"]
    end
    subgraph Z5["Z5 engineering and CI"]
        REL["release.yml: checksums, SBOM, cosign keyless"]
    end
    P3 -- "authenticated session, signed frames" --> SRV
    SRV -- "tensor descriptor" --> MW
    SRV --- SVC
    SVC -. "EI21: may move" .-> TRUST
    P3 -. "flow F28: DENY" .-x CTRL
    REL -- "signed artifacts" --> SRV
```

## Identities, keys and signing (ADR-205)

- **Service identity.** A peer is identified by a service ID that the server knows, and proves possession of the shared secret by answering a one-shot, time-bound nonce challenge with HMAC-SHA256 ([security/auth/identity.go](../../security/auth/identity.go)). The server issues a random session token and binds the service ID, token and capabilities to the connection ([core/identity.go](../../core/identity.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- **Frame keys.** Frames are signed with HMAC-SHA256 over the preamble, header and payload ([protocol/frame.go](../../protocol/frame.go) `SignableBytes`, [security/integrity/hmac.go](../../security/integrity/hmac.go)). Keys must be at least 32 bytes ([config/config.go](../../config/config.go) `MinHMACKeyLength`). Per-service keys are supported (`LoadHMACKeyForService`).
- **Key lifecycle.** An in-memory keyring supports generate, rotate, revoke and expiry ([security/keyring/keyring.go](../../security/keyring/keyring.go)); operational guidance is in [docs/key-management.md](../key-management.md). No package in the repository imports the keyring yet.
- **Tensor capability binding.** A descriptor must declare at least one capability claim, and a message that carries it must assert one of those claims ([protocol/tensor_message.go](../../protocol/tensor_message.go)).
- **Release signing.** `release.yml` signs release files with Sigstore cosign in keyless mode (workflow `id-token: write`), writes `SHA256SUMS.txt` and attaches optional GPG signatures when a key secret is configured ([release.yml](../../.github/workflows/release.yml)).

## Supply-chain controls

| Control | Path |
| --- | --- |
| No third-party Go modules (standard library only) | [go.mod](../../go.mod), [go.sum](../../go.sum) |
| C SDK links no third-party library | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) |
| CodeQL analysis for Go | [codeql.yml](../../.github/workflows/codeql.yml) |
| OSSF Scorecard | [scorecard.yml](../../.github/workflows/scorecard.yml) |
| Weekly `govulncheck` | [weekly.yml](../../.github/workflows/weekly.yml) |
| Dependabot for Actions and Go modules | [.github/dependabot.yml](../../.github/dependabot.yml) |
| CycloneDX and SPDX SBOMs, checksums, cosign signatures on release | [release.yml](../../.github/workflows/release.yml) |
| SPDX headers and REUSE metadata | [.reuse/dep5](../../.reuse/dep5), source headers |
| Review rule on all paths | [CODEOWNERS](../../CODEOWNERS) |
| Linked-issue policy from the organisation at a pinned commit | [linked-issue.yml](../../.github/workflows/linked-issue.yml) |
| Vulnerability reporting route | [SECURITY.md](../../SECURITY.md) |

## Controls present today

| Control | Path |
| --- | --- |
| Frame integrity: HMAC-SHA256 signing and constant-time comparison | [security/integrity/hmac.go](../../security/integrity/hmac.go), [core/endpoint.go](../../core/endpoint.go) `verifyFrameIntegrity` |
| Replay protection: sliding sequence window per server endpoint | [security/replay/tracker.go](../../security/replay/tracker.go), [core/endpoint.go](../../core/endpoint.go) |
| Challenge-response authentication with challenge TTL and session TTL; session revocation and expiry sweep; legacy authentication refused by default | [security/auth/identity.go](../../security/auth/identity.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Identity binding: after authentication, messages whose source or session differ from the bound peer are rejected before dispatch | [core/identity.go](../../core/identity.go), [core/endpoint.go](../../core/endpoint.go), `DispatchFor` in [core/router.go](../../core/router.go), `RouteFor` in [services/broker/broker.go](../../services/broker/broker.go), `RecordHeartbeatFor` in [services/health/health.go](../../services/health/health.go) |
| Capability authorization: per-peer capability list and capability-to-action allowlist | [security/capability/checker.go](../../security/capability/checker.go), [core/endpoint.go](../../core/endpoint.go) `ValidateCapability` |
| Policy rules with default-deny option and operator-confirm verdict | [services/policy/policy.go](../../services/policy/policy.go) |
| Bounded framing: 1 MiB header-plus-payload ceiling; bounded length-prefixed reads; bounded tensor descriptor decode | [protocol/frame.go](../../protocol/frame.go), [transport/transport.go](../../transport/transport.go), [protocol/tensor.go](../../protocol/tensor.go) |
| Tensor span bookkeeping: overlapping live spans in one segment are refused | [protocol/tensor_registry.go](../../protocol/tensor_registry.go) |
| Resource limits: connection limit, handshake timeout, idle read deadline | [config/config.go](../../config/config.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Transport confidentiality options: TLS 1.2 minimum and mutual TLS; AES-256-GCM payload helpers | [transport/tcp/tls_config.go](../../transport/tcp/tls_config.go), [security/encryption/aes.go](../../security/encryption/aes.go) |
| Audit records for authentication, capability, policy and connection decisions; audit files opened append-only with mode 0600 | [services/audit/audit.go](../../services/audit/audit.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Tests for these controls | For example [tests/security_test.go](../../tests/security_test.go), [core/endpoint_identity_test.go](../../core/endpoint_identity_test.go), [security/auth/identity_binding_test.go](../../security/auth/identity_binding_test.go), [transport/tcp/tcp_tls_test.go](../../transport/tcp/tcp_tls_test.go), [protocol/tensor_registry_test.go](../../protocol/tensor_registry_test.go), fuzz tests in [protocol/fuzz_test.go](../../protocol/fuzz_test.go) and [security/integrity/fuzz_test.go](../../security/integrity/fuzz_test.go) |

The presence of a test is recorded here; test results and coverage are not verified by this document.

## Controls the design requires

These are design requirements, stated generically.

- **Same-host messaging rule.** Peer and session authentication, scoped operation, bounded framing, replay and resource protection on every eIPC path, in every implementation of the wire format (`architecture.md` §5.2).
- **No control authority from transport.** Authentication or capability on an eIPC link never grants physical control; the controller independently rechecks mode, sensor state, bounds, epoch and deadline (ADR-207 clause 2).
- **Identity delegated to eSec.** No repository-local identity authority is used in an EoS profile; identity and policy authority belong to eSec in Z1 (ADR-207 clauses 3 and 8; EI21).
- **Freshness and epoch.** Requests carry epoch, freshness and expiry so receivers can reject stale or replayed commands across restarts (EC10, EC18; EI09).
- **Discovery is not authentication.** A registry or discovery result never authenticates a peer, and stale entries are handled (register G12, A12, CP01).
- **Isolation evidence.** Any isolation claim needs MPU, MMU, IOMMU, ACL or equivalent enforcement plus tests (ADR-207 clause 10).
- **Admission.** eIPC enters a profile only after the EI15 admission check, with Beta as the proposed minimum maturity at G3 (`architecture.md` §11; ADR-207 clause 9).
- **Authority separation.** Signing and evidence lanes run only in allowlisted workflow files, build credentials are separate from signing and field credentials, and release signatures come from the independent signer (ADR-205 clauses 1 and 8; flows F24, F25).
- **Claims.** Security and compliance statements cite evidence (EI16).

### Forbidden flows the design requires eIPC to deny

From the baseline [flow matrix](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/baseline/flow-matrix.csv) (all with authority "DENY"). The required control is stated generically; "structure today" names facts in the code that bear on the flow, without assessing them. End-to-end flow stage 10 asks owning repositories for a negative test of each forbidden flow in `ci.yml`; none exists here.

| Flow | Source to destination | Negative acceptance | Applies to eIPC as | Required control | Structure today | Negative test |
| --- | --- | --- | --- | --- | --- | --- |
| flow F28 | Z3 any to Z0 output or driver | Direct access negative test | Carrier that must not become a path | No eIPC handler, route or service forwards a Z3 message to a HAL, driver or actuator; actuator requests go through `deviced` and the controller's own checks (flow F08, flow F09) | No HAL or driver code in the repository; policy defaults and the example capability table name actuator actions ([services/policy/policy.go](../../services/policy/policy.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)); [docs/use-cases.md](../use-cases.md) §1 conflicts (EI21; gap in [README.md](README.md#gaps)) | None |
| flow F29 | Z3 any to Z1 key export or audit delete | No raw keys or audit deletion | Holder of keys and audit records in Z2 | No message type or service returns key material or deletes audit records | `audit.Logger` has `Log` and `Close` only ([services/audit/audit.go](../../services/audit/audit.go)); keyring and authenticator are in-process Go APIs with no message type ([security/keyring/keyring.go](../../security/keyring/keyring.go)) | None |
| flow F30 | Z2 ordinary or Z3 any to Z4 activation or slot write | No maintenance access without separate role | Carrier that must not carry maintenance | Maintenance approval travels only on the separate maintenance API (flow F18) | No update code; the policy default rule set names `firmware:update` with a confirm verdict ([services/policy/policy.go](../../services/policy/policy.go)) | None |
| flow F31 | Z5 coding agent or CI identity to Z5 production signing key | Self-sign or self-approve rejected | Producer of release artefacts | Production signatures come from the independent signer; CI identities cannot reach production keys (ADR-205) | Release signing runs inside the release job with a keyless workflow identity ([release.yml](../../.github/workflows/release.yml)); lane conformance is EI27 | Not applicable to code tests |
| flow F32 | Z6 cloud or fleet to Z0 actuator | Remote command bypass fails | Owner of a TCP/TLS transport that can cross hosts | The cross-host transport gets a zone or "outside every profile" and never carries remote commands to Z0 | [transport/tcp/tcp.go](../../transport/tcp/tcp.go); zone placement is EI30 | None |
| flow F33 | Z3 model worker to arbitrary network or device node | Sandbox negative test | Library a worker may link | eIPC opens no connection on a peer's behalf; worker sandboxing belongs to the worker owner (eAI) | The broker sends only to subscribed endpoints ([services/broker/broker.go](../../services/broker/broker.go)); no proxy or forwarding code | Not applicable as owner |
| flow F34 | MQTT any topic to Z0 raw actuation | Broker ACK or retained command is not permission | Not applicable (no MQTT); same rule for eIPC delivery | A broker delivery or `ack` is never treated as permission or completion | Broker audit records "delivered" for a successful send ([services/broker/broker.go](../../services/broker/broker.go)); `AckEvent.Status` is free text ([core/events.go](../../core/events.go)) | None |

## Private advisories

Open security findings are tracked through private security advisories (backlog item EI15); this document does not describe them.

## Current state

- The controls listed above cite the Go library and the reference server. The C SDK ([sdk/c/](../../sdk/c/CMakeLists.txt)) is a second implementation of wire format v1. This document records where controls exist and does not assess either implementation.
- Identity, capability tables and policy rules are configured inside eIPC (example tables in [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go); rules in [services/policy/policy.go](../../services/policy/policy.go)).
- Security documentation includes [docs/security-model.md](../security-model.md), [docs/key-management.md](../key-management.md), [SECURITY.md](../../SECURITY.md) and [SECURITY-STANDARDS.md](../../SECURITY-STANDARDS.md); their reconciliation verdicts are in [README.md](README.md#in-repository-design-documents-and-local-adrs).

## Target state (v10.2.1)

- eIPC keeps transport-local controls (framing, integrity, replay window, session binding) and delegates identity, policy and audit authority to eSec where EI21 decides they move.
- The EC10 envelope gains the freshness, epoch and correlation fields the receivers need (EI09).
- Every forbidden flow in the table above that applies to eIPC has a negative test in `ci.yml` (end-to-end flow stage 10).
- A reference record for ADR-207 states the current home and target owner of each eIPC security-relevant role.
- Claims in security documents are backed by evidence or removed (EI16).

## Gaps that are not security findings

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| eIPC holds its own service identity table and authenticator; ADR-207 delegates identity in EoS profiles to eSec, and the boundary decision is not recorded | [security/auth/identity.go](../../security/auth/identity.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go); ADR-207 clause 8 | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)) |
| No ADR-207 reference record (current home versus target owner) | No `decisions/RATIFY-ADR-207.md` | [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) |
| Security policy lists standards and an SBOM location without evidence, and its supported-version table (`0.1.x`) does not match the tags (up to `v3.0.1`) | [SECURITY.md](../../SECURITY.md) "Standards" and "Supported Versions"; `docs/compliance/ISO_20243_OTTPS.md` | EI16 ([.github#57](https://github.com/embeddedos-org/.github/issues/57)) |
| The cross-host TCP/TLS transport has no zone | [transport/tcp/tcp.go](../../transport/tcp/tcp.go); EI30 acceptance names "the eIPC cross-host TCP/TLS transport" | EI30 ([.github#62](https://github.com/embeddedos-org/.github/issues/62)) |
| No negative test exists for the forbidden flows that apply to eIPC (F28, F29, F30, F32, F34), and no backlog item carries the stage 10 forbidden-flow test lane for owning repositories | End-to-end flow stage 10 "Evidence and CI lane" ("jobs TBD"); `grep` for F28 to F34 in `backlog/ecosystem-backlog.yaml` finds only the increment-renaming note; no test in [tests/](../../tests/security_test.go) or package tests is named for these flows | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
