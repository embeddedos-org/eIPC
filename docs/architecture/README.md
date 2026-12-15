# eIPC: architecture document set

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

This directory holds the architecture of eIPC in the eight-file layout of the organisation [architecture template](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/architecture-template.md). The [adoption map](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/adoption-map.md) assigns eIPC the **full set**. No section of `architecture.md` is named as a seed for eIPC, so every file is written from the repository's own code, with the eIPC rows of the organisation ownership table (`architecture.md` §2), the communication matrix (§5.2), the minimal deployment table (§5.1) and the contract index used for the target state.

In one sentence: eIPC is a Go module (`github.com/embeddedos-org/eipc`, [go.mod](../../go.mod)) with a C SDK ([sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt)) that exchanges HMAC-signed, length-prefixed frames over pluggable transports, plus a reference server, a client, a debugging CLI and five in-process services ([README.md](../../README.md)).

## Role in the ecosystem

| Item | Value | Source |
| --- | --- | --- |
| Adoption-map role | Inter-process communication framing (EC10 interim) | adoption map, eIPC row |
| Runtime layer | L5 Platform services ("eIPC, MQTT and eNet") | `architecture.md` §1.2 |
| Product family | EoS Connect and Trust (local messaging, device APIs, identity and policy), with eNet and eSec | `architecture.md` §1.1 |
| Trust zone of the optional `eipc-server` unit | Z2 local services | `architecture.md` §5.1, ADR-207 |
| Authoritative responsibility (target) | Peer-authenticated host messaging and suitable bindings | `architecture.md` §2 |
| Explicitly not owned (target) | Physical control permission from transport alone; MCU Go daemon | `architecture.md` §2 |
| Interim authority | Runtime framing for EC10 until OD-4 names a permanent contract home | ADR-203 clause 4, OD-4 |
| End-to-end stages that name eIPC | 9 Deploy (host messaging; EC10 bound to eIPC `protocol/*.go` for framing), 10 Operate (with eNet), 12 Feedback and change (false compliance documents, EIPC-02) | [end-to-end flow](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/end-to-end-flow.md) |
| Gate | G3 secure local link: Beta is the proposed minimum for trust, IPC and update components (eSec, eIPC, eFirmware, eBoot) | `architecture.md` §11, §12.1 |

## Audited maturity

**Alpha** (Phase 1 audit, 2026-12-15, as printed in the adoption map). This set makes no claim beyond that level. The repository README labels itself "Experimental" ([README.md](../../README.md), "Status"); both are levels of the organisation maturity scale, and the README label is the more conservative one.

## Document index

| File | Content |
| --- | --- |
| [SYSTEM-OVERVIEW.md](SYSTEM-OVERVIEW.md) | Purpose, scope, context diagram, build targets, current and target state |
| [COMPONENT-DESIGN.md](COMPONENT-DESIGN.md) | Packages, binaries and C SDK; public interfaces; extension points; service boundary question (EI21) |
| [DATA-FLOW.md](DATA-FLOW.md) | Wire frame, header and message envelope; EC10, EC17 and EC18 mapping; persistence; release evidence |
| [DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md) | Toolchain and CI pins; organisation repositories consumed and consuming; licence |
| [EXECUTION-FLOW.md](EXECUTION-FLOW.md) | Entry points, connection and handshake sequence, CI and release flow, end-to-end stages |
| [ERROR-HANDLING.md](ERROR-HANDLING.md) | Error values and status codes, timeouts, retries, pass/fail/not-run rules (ADR-208), logging |
| [SECURITY-ARCHITECTURE.md](SECURITY-ARCHITECTURE.md) | Assets, trust boundaries, keys and signing, controls present and controls required |

## Organisation ADRs

The adoption map lists eIPC as a reference (ref) repository for ADR-203 and ADR-207. Both ADRs are Proposed in the organisation register.

| ADR | Relation | Consequence for eIPC | Ratification status in this repository |
| --- | --- | --- | --- |
| [ADR-203](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-203-one-composer-one-contract-index-domain-owned-schemas.md) one composer, one contract index, domain-owned schemas | ref | Interim EC10 framing authority | Not recorded. `decisions/RATIFY-ADR-203.md` does not exist at this commit; the repository has no `decisions/` directory |
| [ADR-207](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-207-runtime-domains-trust-zones-and-local-control-authority.md) runtime domains, trust zones and local control authority | ref | Record current home versus target owner for each runtime role | Not recorded. `decisions/RATIFY-ADR-207.md` does not exist at this commit |
| [ADR-205](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-205-separate-draft-evidence-generation-signing-and-field-authority.md) separate drafting, evidence, generation, signing and field authority | Cited | Signing and evidence lanes run only in allowlisted workflow files (clause 8) | No record required by the adoption map |
| [ADR-208](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-208-typed-evidence-per-target-operation-and-artifact.md) typed evidence per target, operation and artifact | Cited | A timeout or a stub is never a pass; EIPC-02 is named in its context | No record required by the adoption map |

## Contracts produced and consumed

From the [contract index](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/contracts/contract-index.csv). eIPC is a consumer of all three rows; for EC10 it is also the interim framing authority.

| Contract | eIPC role | Current schema reference | Current state in this repository |
| --- | --- | --- | --- |
| EC10 Observation / request / result | Consumer; interim framing authority (until OD-4) | eIPC `protocol/*.go` (ref_kind "existing") | Frame and header in [protocol/frame.go](../../protocol/frame.go) and [protocol/header.go](../../protocol/header.go); envelope and payload types in [core/message.go](../../core/message.go), [core/types.go](../../core/types.go) and [core/events.go](../../core/events.go). Several EC10 minimum-semantics fields are absent (see [DATA-FLOW.md](DATA-FLOW.md#gaps)) |
| EC17 Status/error | Consumer (every runtime component also produces it) | none | Go error values in [core/errors.go](../../core/errors.go) and per-package errors; C `eipc_status_t` in [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h). Not namespaced |
| EC18 Time/counter | Consumer | none | RFC 3339 timestamp string and per-connection `sequence` in the header; no epoch or clock-uncertainty field |

## Backlog items owned

| Item | Title | eIPC part | GitHub issue |
| --- | --- | --- | --- |
| EI09 | Authenticated runtime events, model admission, context (co-owner) | Record whether broker, registry, health, policy and audit stay transport-local or move to eSec or eDB; carry MQTT expiry and correlation in the EC10 envelope | [eSec#21](https://github.com/embeddedos-org/eSec/issues/21) |
| EI16 | Claims and evidence cleanup (co-owner) | Correct or remove the false compliance documents (EIPC-02); retitle "Production Ready" and "Production Release" releases | [.github#57](https://github.com/embeddedos-org/.github/issues/57) |
| EI21 | Component boundary migrations (co-owner) | For broker, registry, health, policy and audit, record whether each stays transport-local or moves to eSec or eDB, and move the ones that move, with tests | [eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140) |

Repository issues that track gaps named in this set: [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101) (consolidate CI workflows into the allowlist).

## Repository-local ADRs

None. The repository has no `docs/adr/` or `decisions/` directory at this commit. The adoption map asks every repository for an ADR directory; the first records expected are the two reference records above. Design notes that are not ADRs exist in [docs/architecture.md](../architecture.md), [docs/security-model.md](../security-model.md), [docs/key-management.md](../key-management.md) and [docs/track1/](../track1/tensor-transport.md).

## Organisation design

- Package: <https://github.com/embeddedos-org/.github/tree/master/docs/ecosystem>
- End-to-end flow: <https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/end-to-end-flow.md>
- Adoption issue: <https://github.com/embeddedos-org/eIPC/issues/103>
- Backlog issues: [EI09 eSec#21](https://github.com/embeddedos-org/eSec/issues/21), [EI16 .github#57](https://github.com/embeddedos-org/.github/issues/57), [EI21 eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140)

## Where eIPC sits

```mermaid
flowchart LR
    subgraph L5["L5 Platform services"]
        EIPC["eIPC (Go module + C SDK)"]
        MQTT["MQTT client in eos/net"]
        ENET["eNet (design only)"]
    end
    L4["L4 Trust: eSec (target policy, identity, audit)"]
    L6["L6 Context and data: eDB"]
    L7["L7 Intelligence: eAI, eNI research"]
    STACK["embeddedos-stack (eai-edge profile)"]
    EIPC -- "EC10 framing (interim authority)" --> L6
    L7 -- "optional C SDK use" --> EIPC
    EIPC -. "EI21: services may move" .-> L4
    EIPC -. "EI21: services may move" .-> L6
    STACK -- "pins eIPC tag" --> EIPC
```

## How to keep the set current

1. When a pull request changes a cited path, a public interface, a workflow or a version string, update the affected file and the "Last verified against" line.
2. Re-run the path check before merging: every path in a "Current state" section must exist at the recorded commit.
3. When an organisation ADR is ratified here, add the record under `decisions/` and update the table above.
4. When a gap is closed, remove its row and link the closing pull request in the commit message; when a new gap is found, open an issue first and cite it.
5. Older design notes (`docs/architecture.md`, `docs/security-model.md`) stay as they are until a maintainer decides whether this set supersedes them (see [SYSTEM-OVERVIEW.md](SYSTEM-OVERVIEW.md#gaps)).

## Gap tracking

The gaps in this set that no existing backlog item covered are tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (one checklist; P1 gaps have their own linked issues). Organisation-level gaps found in the same pass became backlog items EI27 to EI35 in the [ecosystem backlog](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/backlog/ecosystem-backlog.yaml).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| No ADR directory: no reference records for ADR-203 and ADR-207 and no local ADR log | No `decisions/` or `docs/adr/` directory at ae9714e; adoption map "Architecture documents" column | [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) |
| Compliance and production claims without evidence (EIPC-02) | `docs/compliance/`, `docs/qms/quality_management_system.md`, `docs/book/book.md` "Standards Compliance", "Standards" in [SECURITY.md](../../SECURITY.md), "Production Release" entries in [CHANGELOG.md](../../CHANGELOG.md), GitHub releases v1.0.0 "Production Release" and v1.4.0 "Production Ready" | EI16 ([.github#57](https://github.com/embeddedos-org/.github/issues/57)) |
| Version identifiers disagree across the repository | [Makefile](../../Makefile) `VERSION ?= 0.2.0`; [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) `VERSION 1.0.0`; [CITATION.cff](../../CITATION.cff) `3.0.0`; [SECURITY.md](../../SECURITY.md) supports `0.1.x`; tags reach `v3.0.1`; latest GitHub release is v1.9.0 | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
