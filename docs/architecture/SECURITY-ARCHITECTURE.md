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
| Audit trail | JSON lines on stdout or a file ([services/audit/audit.go](../../services/audit/audit.go)) |
| Release artifacts, checksums, SBOMs and signatures | GitHub releases produced by [release.yml](../../.github/workflows/release.yml) |
| Source and workflow definitions | This repository; review rule in [CODEOWNERS](../../CODEOWNERS) |

## Trust boundaries and zones (ADR-207)

| Boundary | Description |
| --- | --- |
| Process to process | Each peer is a separate process and exchanges frames through an endpoint ([core/endpoint.go](../../core/endpoint.go)). Per ADR-207 clause 10, a process boundary alone is not isolation evidence |
| Transport | Unix domain socket, loopback TCP (default listen address `127.0.0.1:9090`, [config/config.go](../../config/config.go)), or TCP with TLS or mutual TLS ([transport/tcp/tls_config.go](../../transport/tcp/tls_config.go)) |
| Zone placement | The optional `eipc-server` unit is a Z2 local service (`architecture.md` §5.1). Peers may be Z2 services or Z3 model workers, apps and agents. eIPC has no Z0 control authority: physical control permission does not come from transport alone (`architecture.md` §2; ADR-207 clause 2) |
| Engineering and release | CI and release run in GitHub Actions (Z5) and publish artifacts consumed by embeddedos-stack and others |

```mermaid
flowchart LR
    subgraph Z3["Z3 model workers, apps, agents"]
        P3["peer process"]
    end
    subgraph Z2["Z2 local services"]
        SRV["eipc-server or embedding service"]
        SVC["broker, registry, health, policy, audit (in-process)"]
    end
    subgraph Z1["Z1 identity, policy, keys, audit (eSec target)"]
        TRUST["eos-trustd / eos-auditd (not implemented)"]
    end
    subgraph Z0["Z0 device controller"]
        CTRL["controller rechecks mode, bounds, epoch, deadline, no eIPC path to actuators (ADR-207)"]
    end
    subgraph Z5["Z5 engineering and CI"]
        REL["release.yml: checksums, SBOM, cosign keyless"]
    end
    P3 -- "authenticated session, signed frames" --> SRV
    SRV --- SVC
    SVC -. "EI21: may move" .-> TRUST
    REL -- "signed artifacts" --> SRV
```

## Identities, keys and signing (ADR-205)

- **Service identity.** A peer is identified by a service ID that the server knows, and proves possession of the shared secret by answering a one-shot, time-bound nonce challenge with HMAC-SHA256 ([security/auth/identity.go](../../security/auth/identity.go)). The server issues a random session token and binds the service ID, token and capabilities to the connection ([core/identity.go](../../core/identity.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)).
- **Frame keys.** Frames are signed with HMAC-SHA256 over the preamble, header and payload ([protocol/frame.go](../../protocol/frame.go) `SignableBytes`, [security/integrity/hmac.go](../../security/integrity/hmac.go)). Keys must be at least 32 bytes ([config/config.go](../../config/config.go) `MinHMACKeyLength`). Per-service keys are supported (`LoadHMACKeyForService`).
- **Key lifecycle.** An in-memory keyring supports generate, rotate, revoke and expiry ([security/keyring/keyring.go](../../security/keyring/keyring.go)); operational guidance is in [docs/key-management.md](../key-management.md).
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
| Challenge-response authentication with challenge TTL and session TTL; session revocation and expiry sweep | [security/auth/identity.go](../../security/auth/identity.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Identity binding: after authentication, messages whose source or session differ from the bound peer are rejected before dispatch | [core/identity.go](../../core/identity.go), [core/endpoint.go](../../core/endpoint.go), `DispatchFor` in [core/router.go](../../core/router.go), `RouteFor` in [services/broker/broker.go](../../services/broker/broker.go), `RecordHeartbeatFor` in [services/health/health.go](../../services/health/health.go) |
| Capability authorization: per-peer capability list and capability-to-action allowlist | [security/capability/checker.go](../../security/capability/checker.go), [core/endpoint.go](../../core/endpoint.go) `ValidateCapability` |
| Policy rules with default-deny option and operator-confirm verdict | [services/policy/policy.go](../../services/policy/policy.go) |
| Bounded framing: 1 MiB header-plus-payload ceiling; bounded length-prefixed reads | [protocol/frame.go](../../protocol/frame.go), [transport/transport.go](../../transport/transport.go) |
| Resource limits: connection limit, handshake timeout, idle read deadline | [config/config.go](../../config/config.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Transport confidentiality options: TLS and mutual TLS; AES-256-GCM payload helpers | [transport/tcp/tls_config.go](../../transport/tcp/tls_config.go), [security/encryption/aes.go](../../security/encryption/aes.go) |
| Audit records for authentication, capability, policy and connection decisions | [services/audit/audit.go](../../services/audit/audit.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) |
| Tests for these controls | For example [tests/security_test.go](../../tests/security_test.go), [core/endpoint_identity_test.go](../../core/endpoint_identity_test.go), [security/auth/identity_binding_test.go](../../security/auth/identity_binding_test.go), [transport/tcp/tcp_tls_test.go](../../transport/tcp/tcp_tls_test.go), fuzz tests in [protocol/fuzz_test.go](../../protocol/fuzz_test.go) and [security/integrity/fuzz_test.go](../../security/integrity/fuzz_test.go) |

The presence of a test is recorded here; test results and coverage are not verified by this document.

## Controls the design requires

These are design requirements, stated generically.

- **Same-host messaging rule.** Peer and session authentication, scoped operation, bounded framing, replay and resource protection on every eIPC path (`architecture.md` §5.2).
- **No control authority from transport.** Authentication or capability on an eIPC link never grants physical control; the controller independently rechecks mode, sensor state, bounds, epoch and deadline (ADR-207 clause 2).
- **Identity delegated to eSec.** No repository-local identity authority is used in an EoS profile; identity and policy authority belong to eSec in Z1 (ADR-207 clauses 3 and 8; EI21).
- **Freshness and epoch.** Requests carry epoch, freshness and expiry so receivers can reject stale or replayed commands across restarts (EC10, EC18; EI09).
- **Isolation evidence.** Any isolation claim needs MPU, MMU, IOMMU, ACL or equivalent enforcement plus tests (ADR-207 clause 10).
- **Admission.** eIPC enters a profile only after the EI15 admission check, with Beta as the proposed minimum maturity at G3 (`architecture.md` §11).
- **Authority separation.** Signing and evidence lanes run only in allowlisted workflow files, and build credentials are separate from signing and field credentials (ADR-205 clauses 1 and 8).
- **Claims.** Security and compliance statements cite evidence (EI16).

## Private advisories

Open security findings are tracked through private security advisories (backlog item EI15); this document does not describe them.

## Current state

- The controls listed above are implemented in the Go library and used by the reference server. The C SDK is a separate implementation of wire format v1 with its own framing and integrity code ([sdk/c/src/](../../sdk/c/src/eipc_hmac.c)).
- Identity, capability tables and policy rules are configured inside eIPC (example tables in [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go); rules in [services/policy/policy.go](../../services/policy/policy.go)).
- Security documentation includes [docs/security-model.md](../security-model.md), [docs/key-management.md](../key-management.md), [SECURITY.md](../../SECURITY.md) and [SECURITY-STANDARDS.md](../../SECURITY-STANDARDS.md).

## Target state (v10.2.1)

- eIPC keeps transport-local controls (framing, integrity, replay window, session binding) and delegates identity, policy and audit authority to eSec where EI21 decides they move.
- The EC10 envelope gains the freshness, epoch and correlation fields the receivers need (EI09).
- A reference record for ADR-207 states the current home and target owner of each eIPC security-relevant role.
- Claims in security documents are backed by evidence or removed (EI16).

## Gaps that are not security findings

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| eIPC holds its own service identity table and authenticator; ADR-207 delegates identity in EoS profiles to eSec, and the boundary decision is not recorded | [security/auth/identity.go](../../security/auth/identity.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go); ADR-207 clause 8 | EI21 ([eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)) |
| No ADR-207 reference record (current home versus target owner) | No `decisions/RATIFY-ADR-207.md` | [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) |
| Security policy lists standards and an SBOM location without evidence, and its supported-version table (`0.1.x`) does not match the tags (up to `v3.0.1`) | [SECURITY.md](../../SECURITY.md) "Standards" and "Supported Versions"; `docs/compliance/ISO_20243_OTTPS.md` | EI16 ([.github#57](https://github.com/embeddedos-org/.github/issues/57)) |
