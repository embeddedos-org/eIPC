# eIPC: architecture document set

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

This directory holds the architecture of eIPC in the eight-file layout of the organisation [architecture template](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/architecture-template.md). The [adoption map](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/adoption-map.md) assigns eIPC the **full set**. No section of `architecture.md` is named as a seed for eIPC, so every file is written from the repository's own code, with the eIPC rows of the organisation ownership table (`architecture.md` §2), the communication matrix (§5.2), the minimal deployment table (§5.1), the component catalog, the capability register, the flow matrix and the contract index used for the target state and for the design-flow traceability below.

In one sentence: eIPC is a Go module (`github.com/embeddedos-org/eipc`, [go.mod](../../go.mod)) with a C SDK ([sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt)) that exchanges HMAC-signed, length-prefixed frames over pluggable transports, plus a reference server, a client, a debugging CLI, five in-process services and a zero-copy tensor descriptor format ([README.md](../../README.md), [protocol/tensor.go](../../protocol/tensor.go)).

## Role in the ecosystem

| Item | Value | Source |
| --- | --- | --- |
| Adoption-map role | Inter-process communication framing (EC10 interim) | adoption map, eIPC row |
| Runtime layer | L5 Platform services ("eIPC, MQTT and eNet") | `architecture.md` §1.2 |
| Product family | EoS Connect and Trust (local messaging, device APIs, identity and policy), with eNet and eSec | `architecture.md` §1.1 |
| Catalog cluster | "eIPC and broker": implementation home eIPC and upstream Mosquitto; authenticated peer and message to delivery/result contract; no implicit authorization, bounded frames, replay tests | [component catalog](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/baseline/component-catalog.md) |
| Trust zone of the optional `eipc-server` unit | Z2 local services | `architecture.md` §5.1, ADR-207 |
| Communication-matrix row | "Same host processes": Unix socket or eIPC; peer and session authentication, scoped operation, bounded framing, replay and resource protection | `architecture.md` §5.2 |
| Authoritative responsibility (target) | Peer-authenticated host messaging and suitable bindings | `architecture.md` §2 |
| Explicitly not owned (target) | Physical control permission from transport alone; MCU Go daemon | `architecture.md` §2 |
| Interim authority | Runtime framing for EC10 until OD-4 names a permanent contract home | ADR-203 clause 4, OD-4 |
| End-to-end stages that name eIPC | 9 Deploy (host messaging; EC10 bound to eIPC `protocol/*.go` for framing), 10 Operate (with eNet), 12 Feedback and change (false compliance documents, EIPC-02) | [end-to-end flow](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/end-to-end-flow.md) |
| Gate | G3 secure local link: Beta is the proposed minimum for trust, IPC and update components (eSec, eIPC, eFirmware, eBoot) | `architecture.md` §11, §12.1 |
| Roadmap track | T13 (G3): real device link, Mosquitto, eIPC, controller ingress and replay/epoch | [roadmap](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/baseline/roadmap.md) |

## Audited maturity

**Alpha** (Phase 1 audit, 2026-12-15, as printed in the adoption map). This set makes no claim beyond that level. The repository README labels itself "Experimental" ([README.md](../../README.md), "Status"); both are levels of the organisation maturity scale, and the README label is the more conservative one.

## Document index

| File | Content |
| --- | --- |
| [SYSTEM-OVERVIEW.md](SYSTEM-OVERVIEW.md) | Purpose, scope, context diagram, build targets, place in the runtime design, current and target state |
| [COMPONENT-DESIGN.md](COMPONENT-DESIGN.md) | One subsection per subsystem (16): path, responsibility, public interface, internal structure, dependencies, tests; Go/C parity; extension points |
| [DATA-FLOW.md](DATA-FLOW.md) | Wire frame, header, envelope, tensor descriptor and audit formats; flow-matrix rows eIPC takes part in; EC10, EC17, EC18 mapping; persistence; evidence |
| [DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md) | Internal package graph; toolchain, CI and tool pins with locations; organisation repositories consumed and consuming; licence |
| [EXECUTION-FLOW.md](EXECUTION-FLOW.md) | Entry points, start-up, handshake, dispatch and tensor attach sequences; every workflow job; place in diagrams 05, 07, 08 and in the end-to-end stages |
| [ERROR-HANDLING.md](ERROR-HANDLING.md) | Every error value per package, C status codes, wire errors, timeouts, retries, pass/fail/not-run rules (ADR-208), logging |
| [SECURITY-ARCHITECTURE.md](SECURITY-ARCHITECTURE.md) | Assets, zones (ADR-207), keys and signing, supply chain, controls present, controls required including the forbidden flows F28 to F34 |

### Subsystem coverage

Subsystems are taken from `git ls-files` at ae9714e. Where a top-level directory holds several independent packages (`transport/`, `security/`, `services/`, `cmd/`), each package has its own entry inside its subsection of [COMPONENT-DESIGN.md](COMPONENT-DESIGN.md). The repository has no vendored third-party code ([DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md#vendored-and-in-tree-third-party-code)).

| Subsystem | Path | Where described | Status |
| --- | --- | --- | --- |
| Message envelope, endpoints, router, lifecycle | [core/](../../core/endpoint.go) | [COMPONENT-DESIGN.md §1](COMPONENT-DESIGN.md#1-core-message-envelope-endpoints-router), DATA-FLOW, EXECUTION-FLOW, ERROR-HANDLING | Described |
| Wire frame, header, codec, tensor descriptors | [protocol/](../../protocol/frame.go) | [COMPONENT-DESIGN.md §2](COMPONENT-DESIGN.md#2-protocol-wire-frame-header-codec-tensor-descriptors), DATA-FLOW | Described |
| Transports (abstraction, tcp, unix, shm, windows) | [transport/](../../transport/transport.go) | [COMPONENT-DESIGN.md §3](COMPONENT-DESIGN.md#3-transport-pluggable-transports) | Described |
| Security helpers (auth, capability, integrity, replay, encryption, keyring) | [security/](../../security/auth/identity.go) | [COMPONENT-DESIGN.md §4](COMPONENT-DESIGN.md#4-security-authentication-and-protection-helpers), SECURITY-ARCHITECTURE | Described |
| In-process services (broker, registry, health, policy, audit) | [services/](../../services/broker/broker.go) | [COMPONENT-DESIGN.md §5](COMPONENT-DESIGN.md#5-services-in-process-services) | Described; boundary undecided (EI21) |
| Configuration | [config/](../../config/config.go) | [COMPONENT-DESIGN.md §6](COMPONENT-DESIGN.md#6-config-environment-configuration) | Described |
| Binaries (`eipc-server`, `eipc-client`, `eipc-cli`) | [cmd/](../../cmd/eipc-server/main.go) | [COMPONENT-DESIGN.md §7](COMPONENT-DESIGN.md#7-cmd-binaries), EXECUTION-FLOW | Described |
| C SDK | [sdk/c/](../../sdk/c/CMakeLists.txt) | [COMPONENT-DESIGN.md §8](COMPONENT-DESIGN.md#8-sdkc-c-sdk) | Described |
| Example | [examples/hello-eipc/](../../examples/hello-eipc/README.md) | [COMPONENT-DESIGN.md §9](COMPONENT-DESIGN.md#9-examples) | Described |
| Repository-level test suites | [tests/](../../tests/integration_test.go) | [COMPONENT-DESIGN.md §10](COMPONENT-DESIGN.md#10-tests-repository-level-suites), ERROR-HANDLING | Described |
| CI and repository automation | [.github/](../../.github/workflows/ci.yml) | [COMPONENT-DESIGN.md §11](COMPONENT-DESIGN.md#11-github-ci-and-repository-automation), EXECUTION-FLOW | Described |
| Build and packaging files | [Makefile](../../Makefile), [Dockerfile](../../Dockerfile), [Doxyfile](../../Doxyfile), [mkdocs.yml](../../mkdocs.yml), [run_all_tests.py](../../run_all_tests.py), [codecov.yml](../../codecov.yml), [.coveragerc](../../.coveragerc) | [COMPONENT-DESIGN.md §12](COMPONENT-DESIGN.md#12-build-and-packaging-files), DEPENDENCY-GRAPH | Described |
| Documentation collection | [docs/](../architecture.md) | [COMPONENT-DESIGN.md §13](COMPONENT-DESIGN.md#13-docs-documentation-collection); reconciled [below](#in-repository-design-documents-and-local-adrs) | Described; several documents conflict or are superseded |
| Promotional media generator | [promo/](../../promo/promo_scene.py) | [COMPONENT-DESIGN.md §14](COMPONENT-DESIGN.md#14-promo-promotional-media) | Described; no design placement needed |
| Agent scaffolding and process documents | [.ai/](../../.ai/architect.md), [AGENTS.md](../../AGENTS.md), [CLAUDE.md](../../CLAUDE.md), [MEMORY.md](../../MEMORY.md) and other root process files, [llms.txt](../../llms.txt) | [COMPONENT-DESIGN.md §15](COMPONENT-DESIGN.md#15-agent-scaffolding-and-process-documents) | Described; no design placement needed |
| Repository metadata and governance files | [LICENSE](../../LICENSE), [NOTICE](../../NOTICE), [.reuse/dep5](../../.reuse/dep5), [CITATION.cff](../../CITATION.cff), [CODEOWNERS](../../CODEOWNERS), [SECURITY.md](../../SECURITY.md), [CHANGELOG.md](../../CHANGELOG.md) | [COMPONENT-DESIGN.md §16](COMPONENT-DESIGN.md#16-repository-metadata-and-governance-files), DEPENDENCY-GRAPH | Described |

## Design-flow traceability

Every row was checked against the design file named in the first two columns and against the repository at ae9714e. "Partial" means part of the design responsibility has code in this repository and part does not; the evidence column names both. Register owners are logical names ("eIPC registry", "eNet/eIPC streaming"); the [crosswalk](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/crosswalk.md) lists no historical alias for eIPC. Flows are written "flow Fnn" to keep them apart from register entries F01 to F12, none of which eIPC owns.

```mermaid
flowchart LR
    CAT["Catalog: eIPC and broker"] --> REG["Register: A12, G12, E03, D07, I03 and aggregates"]
    REG --> FLOW["Flows: F04-F08, F13-F17, F24-F25; deny F28-F34"]
    FLOW --> CON["Contracts: EC10 interim authority, EC17, EC18, EC07"]
    CON --> STG["Stages 4, 5, 6, 7, 9, 10, 12"]
    STG --> DIA["Diagrams: 02 node RT; 00, 01, 05, 07, 08"]
    REPO["eIPC at ae9714e"] -. "partial" .-> CAT
```

| Kind | Design item | eIPC role | Status | Evidence or reason |
| --- | --- | --- | --- | --- |
| Catalog cluster | eIPC and broker | Implementation home (with upstream Mosquitto) | Partial | Authenticated peer: [security/auth/identity.go](../../security/auth/identity.go), [core/identity.go](../../core/identity.go). Bounded frames: [protocol/frame.go](../../protocol/frame.go) `MaxFrameSize`. Replay tests: [security/replay/tracker_test.go](../../security/replay/tracker_test.go), [tests/security_test.go](../../tests/security_test.go). Delivery/result contract: free-text `AckEvent.Status` only ([core/events.go](../../core/events.go)). The MQTT broker half is Mosquitto, not this repository; [services/broker/broker.go](../../services/broker/broker.go) is an in-process router by message type |
| Catalog cluster | Trust/key/identity/policy (eSec) | Overlap: eIPC holds its own authenticator, policy engine and keyring | Not applicable as owner; overlap recorded | [security/auth/](../../security/auth/identity.go), [services/policy/policy.go](../../services/policy/policy.go), [security/keyring/keyring.go](../../security/keyring/keyring.go); boundary decision EI21 |
| Catalog cluster | Observability (eos/eObserve/eSec) | Overlap: health and audit services | Not applicable as owner; overlap recorded | [services/health/health.go](../../services/health/health.go), [services/audit/audit.go](../../services/audit/audit.go); EI21 |
| Catalog cluster | Accelerator worker (eAI delegates) | Carries tensor descriptors for the worker | Partial | [protocol/tensor.go](../../protocol/tensor.go), [protocol/tensor_registry.go](../../protocol/tensor_registry.go); cross-process mapping is phase 3 in [docs/track1/tensor-transport.md](../track1/tensor-transport.md) §5; no contract row (gap below) |
| Catalog cluster | Build/SDK/CI (bindings) | Produces a C binding of the wire format | Partial | [sdk/c/](../../sdk/c/CMakeLists.txt) is hand-written, not generated; EI02 |
| Catalog cluster | Events and state; OS/runtime/libs | None | Not applicable | Owners eos-eventd/eDB and eos; eIPC stores nothing durable ([DATA-FLOW.md](DATA-FLOW.md#persistence)) |
| Register | A12 Network discovery (owner "eNet; eIPC service registry"; G3) | Co-owner | Partial | In-memory registry with `Lookup` and `FindByCapability` ([services/registry/registry.go](../../services/registry/registry.go)); no network discovery, and registration is not tied to authentication. No backlog item carries A12 (gap below) |
| Register | G12 IPC service registry (owner "eIPC registry + eNet discovery"; G3) | Owner | Partial | `ServiceInfo.Versions` holds protocol versions; there is no instance or address field, no stale-entry handling and no wire message for lookup ([services/registry/registry.go](../../services/registry/registry.go)). No backlog item carries G12 (gap below) |
| Register | S2-11 eDiscovery (refs A12, G12) | Co-owner | Partial | As A12 and G12 |
| Register | S2-20 eAPI (refs I05, G12) | Co-owner of the G12 part | Partial | As G12; I05 (gateway application API) is not eIPC |
| Register | E03 Distributed tracing (owner "eIPC/eFlow/eDB trace contract; host tracing adapter"; G3) | Co-owner of a trace contract | Partial | `request_id` in the header and in audit entries ([protocol/header.go](../../protocol/header.go), [services/audit/audit.go](../../services/audit/audit.go)); no correlation ID that spans event, task, policy and outcome, and no trace contract in the contract index (gap below) |
| Register | S2-25 eTrace (refs E03, E07) | Co-owner of the E03 part | Partial | As E03 |
| Register | S2-06 Observability platform (refs E01 to E10) | Co-owner of the E03 part only | Partial | As E03 |
| Register | D07 Data streaming (owner "eos acquisition; eNet/eIPC streaming"; G3) | Co-owner | Partial | `features` message type and `FeatureStreamEvent` ([core/events.go](../../core/events.go)); bounded in-process ring buffer with back-pressure ([transport/shm/shm.go](../../transport/shm/shm.go)); priority lanes ([core/router.go](../../core/router.go)). No per-data-class overload rule and no loss or freshness record (gap below) |
| Register | S2-18 eMessage (refs D07, D08, A07, I04) | Co-owner of the D07 part | Partial | As D07; A07 and I04 are Mosquitto |
| Register | I03 IoT gateway (owner "gateway profile; eNet/eIPC"; G3 local, G9 cloud) | Co-owner | Not implemented | No device-to-site bridge in the repository; `architecture.md` §5.2 places eIPC on same-host paths only; the cross-host question is open ([eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104), EI30) |
| Register | S2-05 eGateway (refs I03, I04, I05) | Co-owner of the I03 part | Not implemented | As I03 |
| Register | S2-52 eIoT (refs B01 to B05, I01, I03) | Co-owner of the I03 part | Not implemented | As I03 |
| Register (related) | CP01 Unified service discovery; CP02 Version compatibility; CP05 Common event model; V1039 ABI/API versioning and generated bindings | Implementation owner under the logical owner "eos-specs" (no such repository exists) | Partial | CP01 as G12. CP02: `Decode` rejects versions other than 1 ([protocol/frame.go](../../protocol/frame.go) `ErrBadVersion`); no negotiation. CP05: EC10 envelope (EI09). V1039: Go and C are hand-maintained, no golden vectors (EI02) |
| Register (related) | H09, CP08, A07, I04, V1038 | None | Not applicable | Mosquitto (A07, I04), protection rig (H09), offline-operation specification (CP08) and network comparison (V1038) are owned elsewhere; eIPC makes no token or cost claim (ADR-207 clause 6) |
| Flow | flow F05 Z0 device publisher to Z2 broker/eventd | None for the device link | Not applicable | Devices speak MQTT through `eos/net` (ADR-207 clause 6); eIPC has no MQTT code ([go.mod](../../go.mod) has no dependencies) |
| Flow | flow F06, flow F07, flow F08 (Z2 to Z1 authorize; Z2 to Z2 `deviced` request) over "local IPC" | Candidate carrier (same-host row of §5.2) | Partial | Peer and session authentication, capability check, replay window and session expiry exist ([core/endpoint.go](../../core/endpoint.go), [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)); the envelope has no user, target scope, argument digest, expected state, decision reference or request expiry. The flow matrix names no binding (gap below) |
| Flow | flow F04, flow F14 (granted handle; restricted worker IPC) | Candidate carrier of the handle | Partial | Tensor descriptor validation, capability binding and overlap refusal ([protocol/tensor.go](../../protocol/tensor.go), [protocol/tensor_message.go](../../protocol/tensor_message.go), [protocol/tensor_registry.go](../../protocol/tensor_registry.go)); no deadline or lifetime field; cross-process mapping not implemented |
| Flow | flow F15 Z3 model worker to Z2 aid/eventd | Candidate carrier | Not implemented | No typed observation payload with model, version, quality and status in [core/events.go](../../core/events.go) |
| Flow | flow F13 Z3 agent/MCP to Z2 workflowd | None in the design | Not applicable | The typed restricted tool API belongs to the Agent/MCP cluster (EC14); eIPC defines a `tool_request` type only ([core/events.go](../../core/events.go)); in-repository documents claim more (gap below) |
| Flow | flow F16 media frame handle | None | Not applicable | EC19 media buffer belongs to eos media |
| Flow | flow F17 Z2/Z1 producer to Z1 auditd | Producer of audit records | Partial | Audit entries written as JSON lines to stdout or a file ([services/audit/audit.go](../../services/audit/audit.go)); no `auditd` sink exists (EI19); the audit move is EI21 |
| Flow | flow F24, flow F25 CI to independent signer to artifact service | Producer of release candidates | Partial | [release.yml](../../.github/workflows/release.yml) builds, checksums, generates SBOMs and signs in one workflow; the independent-signer lane is EI27 |
| Flow | flow F28 to flow F34 (forbidden) | Must deny where it applies | Required control; no negative tests | See [SECURITY-ARCHITECTURE.md](SECURITY-ARCHITECTURE.md#forbidden-flows-the-design-requires-eipc-to-deny); no test in [tests/](../../tests/security_test.go) or in a package test is named for these flows (gap below) |
| Diagram | `diagrams/02-ownership-and-dependencies.mmd` node RT "eos, eBoot, eFirmware, eNet, eIPC, eSec" | Runtime component fed by the contract index, built by ebuild | Partial | EC10 framing in [protocol/frame.go](../../protocol/frame.go); the ebuild `layers/eipc` copy is unpinned (EB:B01) |
| Diagram | `diagrams/00-end-to-end-flow.mmd` S4, S5, S6, S7, S9, S10, S12 | Owning repository | Partial | See [EXECUTION-FLOW.md](EXECUTION-FLOW.md#place-in-the-end-to-end-flow) |
| Diagram | `diagrams/01-ecosystem.mmd` SW "Build: native SDKs" and REL | SDK producer, release producer | Partial | C SDK and Go binaries; release in allowlisted `release.yml` plus a second release job in `ci.yml` (EI27) |
| Diagram | `diagrams/05-build-dag.mmd` ENV, OS, VERIFY, REL, APPROVE | Host component | Partial | See [EXECUTION-FLOW.md](EXECUTION-FLOW.md#place-in-the-build-dag-diagram-05) |
| Diagram | `diagrams/06-runtime.mmd`, `baseline/diagrams/01-system.mmd`, `baseline/diagrams/04-daemon-readiness.mmd` | Not shown | Not placed | No eIPC node; the broker node is "MQTT broker Z2" or "local Mosquitto"; the optional `eipc-server` unit of `architecture.md` §5.1 is absent (gap below) |
| Diagram | `diagrams/07-update-feedback.mmd` TEST, APPROVE; `diagrams/08-qualification-lanes.mmd` E0, E2 | Owning repository | Partial | See [EXECUTION-FLOW.md](EXECUTION-FLOW.md#place-in-the-update-and-feedback-loop-diagram-07) |
| Diagram | `diagrams/03`, `04`, `09`; `baseline/diagrams/02`, `03`, `05`, `06`, `07`, `08` | None | Not applicable | Adoption journeys, hardware authorization, storage and silicon, hardware, storage, update, control-authority state machine, engineering loop and gate order place no eIPC responsibility; eIPC sessions are not controller authority sessions (baseline 06) |
| Stage | 4 Native build, 5 Verification | Owning repository | Partial | `ci.yml` jobs `test`, `c-tests`, `cross`; no typed receipts (ADR-208, EI28) |
| Stage | 6 Composition | Component pinned by embeddedos-stack | Partial | Two different pins (OD-2, EI01); see [DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md) |
| Stage | 7 Release | Producer | Partial | Two tag-triggered release paths (EI27) |
| Stage | 9 Deploy | Host messaging; optional `eipc-server` Z2 unit | Partial | `cmd/eipc-server` has no test file; unqualified demo (EI09) |
| Stage | 10 Operate | Runtime messaging with eNet | Partial | Replay tests exist; no epoch, outcome-state or forbidden-flow tests |
| Stage | 12 Feedback and change | Claims fix | Not implemented | `docs/compliance/` unchanged (EIPC-02, EI16) |
| Stage | 1, 2, 3, 8, 11 | None | Not applicable | Intent, plan, hardware, factory and update stages place no eIPC responsibility |
| Contract | EC10 Observation / request / result | Consumer; interim framing authority (OD-4) | Partial | Frame, header, envelope ([protocol/](../../protocol/frame.go), [core/message.go](../../core/message.go)); minimum semantics incomplete (EI09) |
| Contract | EC17 Status/error | Consumer (and producer as a runtime component) | Partial | Go sentinels, C `eipc_status_t`, free-text wire errors; not namespaced (EI09) |
| Contract | EC18 Time/counter | Consumer | Partial | RFC 3339 string and per-connection `sequence`; no epoch, clock source or uncertainty (EI09) |
| Contract | EC07 Component release | Producer ("each producer repository") | Partial | Archives, checksums, SBOMs and signatures in [release.yml](../../.github/workflows/release.yml); no component manifest, no single version source (EI27, EI35) |
| Contract | EC11 Model bundle and task | Related: the tensor descriptor carries `model_digest` | Not applicable as party | [protocol/tensor.go](../../protocol/tensor.go) `ModelDigest` is a sha256 reference, not a bundle |
| Contract | Tensor descriptor format; trace/correlation contract | Producer (descriptor); co-owner (trace, per E03) | Not in the contract index | Gaps below |

## Organisation ADRs

The adoption map lists eIPC as a reference (ref) repository for ADR-203 and ADR-207. Both ADRs are Proposed in the organisation register.

| ADR | Relation | Consequence for eIPC | Ratification status in this repository |
| --- | --- | --- | --- |
| [ADR-203](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-203-one-composer-one-contract-index-domain-owned-schemas.md) one composer, one contract index, domain-owned schemas | ref | Interim EC10 framing authority (clause 4); generated bindings are derived (clause 3) | Not recorded. `decisions/RATIFY-ADR-203.md` does not exist at this commit; the repository has no `decisions/` directory |
| [ADR-207](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-207-runtime-domains-trust-zones-and-local-control-authority.md) runtime domains, trust zones and local control authority | ref | Record current home versus target owner for each runtime role (clause 3); no control path from transport (clause 2); identity delegated to eSec (clause 8) | Not recorded. `decisions/RATIFY-ADR-207.md` does not exist at this commit |
| [ADR-205](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-205-separate-draft-evidence-generation-signing-and-field-authority.md) separate drafting, evidence, generation, signing and field authority | Cited | Signing and evidence lanes run only in allowlisted workflow files (clause 8) | No record required by the adoption map |
| [ADR-208](https://github.com/embeddedos-org/.github/blob/master/decisions/ADR-208-typed-evidence-per-target-operation-and-artifact.md) typed evidence per target, operation and artifact | Cited | A timeout or a stub is never a pass; EIPC-02 is named in its context | No record required by the adoption map |

## Contracts produced and consumed

From the [contract index](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/contracts/contract-index.csv). eIPC is a consumer of EC10, EC17 and EC18; for EC10 it is also the interim framing authority. As a producing repository it is a producer of EC07.

| Contract | eIPC role | Current schema reference | Current state in this repository |
| --- | --- | --- | --- |
| EC10 Observation / request / result | Consumer; interim framing authority (until OD-4) | eIPC `protocol/*.go` (ref_kind "existing") | Frame and header in [protocol/frame.go](../../protocol/frame.go) and [protocol/header.go](../../protocol/header.go); envelope and payload types in [core/message.go](../../core/message.go), [core/types.go](../../core/types.go) and [core/events.go](../../core/events.go). Several EC10 minimum-semantics fields are absent (see [DATA-FLOW.md](DATA-FLOW.md#gaps)) |
| EC17 Status/error | Consumer (every runtime component also produces it) | none | Go error values in [core/errors.go](../../core/errors.go) and per-package errors; C `eipc_status_t` in [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h). Not namespaced |
| EC18 Time/counter | Consumer | none | RFC 3339 timestamp string and per-connection `sequence` in the header; no epoch or clock-uncertainty field |
| EC07 Component release | Producer | embeddedos-stack `schemas/component-v1.md` | Release assets from [release.yml](../../.github/workflows/release.yml); no component manifest |

## Backlog items owned

| Item | Title | eIPC part | GitHub issue |
| --- | --- | --- | --- |
| EI09 | Authenticated runtime events, model admission, context (co-owner) | Record whether broker, registry, health, policy and audit stay transport-local or move to eSec or eDB; carry MQTT expiry and correlation in the EC10 envelope | [eSec#21](https://github.com/embeddedos-org/eSec/issues/21) |
| EI16 | Claims and evidence cleanup (co-owner) | Correct or remove the false compliance documents (EIPC-02); retitle "Production Ready" and "Production Release" releases | [.github#57](https://github.com/embeddedos-org/.github/issues/57) |
| EI21 | Component boundary migrations (co-owner) | For broker, registry, health, policy and audit, record whether each stays transport-local or moves to eSec or eDB, and move the ones that move, with tests | [eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140) |
| EI27 | Component release-lane conformance (co-owner) | Exactly one tag-triggered release path in `release.yml`; release fails when the tag differs from the single version source; checksums, SBOM, provenance and EC07 manifest | [.github#60](https://github.com/embeddedos-org/.github/issues/60) |
| EI30 | Trust-zone and plane placement for unplaced components (co-owner) | A zone, or "outside every profile", for the eIPC cross-host TCP/TLS transport | [.github#62](https://github.com/embeddedos-org/.github/issues/62) |
| EI35 | Licence and version metadata consistency (co-owner) | One version source; other version strings generated or removed | [eOffice#142](https://github.com/embeddedos-org/eOffice/issues/142) |

Repository issues that track gaps named in this set: [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101) (consolidate CI workflows into the allowlist), [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) (adoption), [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (design-flow gap checklist).

## Repository-local ADRs

None. The repository has no `docs/adr/` or `decisions/` directory at this commit, and the "Decisions" table of [MEMORY.md](../../MEMORY.md) says "None recorded yet." The adoption map asks every repository for an ADR directory; the first records expected are the two reference records above.

## In-repository design documents and local ADRs

Each document was read at ae9714e and compared with the code and with the organisation design.

| Document | Verdict | Reason |
| --- | --- | --- |
| [docs/architecture.md](../architecture.md) | Superseded in part; conflict in scope | Component, message-flow, handshake, wire-format and package-dependency sections agree with the code. The overview ("communication between ENI and EAI") conflicts with the adoption-map role (EC10 framing, host messaging). This set supersedes it ([eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104)) |
| [docs/security-model.md](../security-model.md) | Agrees on controls; conflict on authority placement | Pipeline steps match [core/endpoint.go](../../core/endpoint.go) and [security/](../../security/auth/identity.go). It presents eIPC as the policy and identity authority; ADR-207 clauses 3 and 8 place that in eSec (EI21) |
| [docs/key-management.md](../key-management.md) | Agrees | Matches the per-service keys in [config/config.go](../../config/config.go) and [security/keyring/keyring.go](../../security/keyring/keyring.go); the target key owner is eSec (ADR-207 clause 3; EI21) |
| [docs/api-reference.md](../api-reference.md) | Agrees | Each of the 20 functions it lists exists in a non-test Go file at ae9714e with the same parameter and result types (two parameter names differ: `NewAuthenticator`, `NewChecker`) |
| [docs/track1/zero-copy-tensor-ipc.md](../track1/zero-copy-tensor-ipc.md) | Superseded | Design sketch (2026-10-05) implemented in part by the next document |
| [docs/track1/tensor-transport.md](../track1/tensor-transport.md) | Agrees | Matches [protocol/tensor.go](../../protocol/tensor.go), [protocol/tensor_message.go](../../protocol/tensor_message.go), [protocol/tensor_registry.go](../../protocol/tensor_registry.go) and [core/tensor_message.go](../../core/tensor_message.go); its phase 3 (cross-process mapping) is not implemented. The descriptor has no contract-index row (gap below) |
| [docs/use-cases.md](../use-cases.md) | Conflict (§1) | §1 shows intents over eIPC reaching a controller that "drives motors"; ADR-207 clause 2 and flows F09 and F28 allow no transport-granted control path (gap below). Sections 2 to 4 agree with the transports |
| [docs/tool-registration-allowlist.md](../tool-registration-allowlist.md), [docs/mcp-attack-classes-ipc.md](../mcp-attack-classes-ipc.md) | Conflict (placement) | They state agent tool-registration requirements as eIPC requirements; the design places tool registries with the Agent/MCP cluster (eVera/eFlow, EC14, flow F13), and eIPC has no tool-registration code (gap below) |
| [docs/performance.md](../performance.md), [docs/benchmarks.md](../benchmarks.md) | Not verified | Latency figures (for example "~1 μs" for the ring buffer) have no measurement record in the repository; benchmark functions exist ([core/benchmark_test.go](../../core/benchmark_test.go), [protocol/benchmark_test.go](../../protocol/benchmark_test.go)) but no results are stored (gap below) |
| [docs/book/book.md](../book/book.md) | Conflict | "Standards Compliance" section (EIPC-02; EI16) |
| `docs/compliance/*.md`, [docs/qms/quality_management_system.md](../qms/quality_management_system.md) | Conflict | Compliance statements without evidence (EIPC-02; ADR-208; EI16) |
| [docs/manifest.json](../manifest.json) | Conflict | Feature claims the code does not show (EI16) |
| `docs/wiki/*.md` | Not a design document | Navigation layer; [docs/wiki/Security.md](../wiki/Security.md) records an older inspected commit |
| [llms.txt](../../llms.txt), [llms-full.txt](../../llms-full.txt) | Conflict (claim) | "per-tenant isolation" appears in no code (`rg -i tenant` matches only `llms.txt`); ADR-207 clause 10 (gap below). `llms-full.txt` is a hand-made concatenation of the documents above |

## Organisation design

- Package: <https://github.com/embeddedos-org/.github/tree/master/docs/ecosystem>
- End-to-end flow: <https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/end-to-end-flow.md>
- Adoption issue: <https://github.com/embeddedos-org/eIPC/issues/103>
- Backlog issues: [EI09 eSec#21](https://github.com/embeddedos-org/eSec/issues/21), [EI16 .github#57](https://github.com/embeddedos-org/.github/issues/57), [EI21 eOffice#140](https://github.com/embeddedos-org/eOffice/issues/140), [EI27 .github#60](https://github.com/embeddedos-org/.github/issues/60), [EI30 .github#62](https://github.com/embeddedos-org/.github/issues/62), [EI35 eOffice#142](https://github.com/embeddedos-org/eOffice/issues/142)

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
    L7 -- "optional C SDK use, tensor descriptors" --> EIPC
    EIPC -. "EI21: services may move" .-> L4
    EIPC -. "EI21: services may move" .-> L6
    STACK -- "pins eIPC tag" --> EIPC
```

## How to keep the set current

1. When a pull request changes a cited path, a public interface, a workflow or a version string, update the affected file and the "Last verified against" line.
2. Re-run the path check before merging: every path in a "Current state" section must exist at the recorded commit.
3. When an organisation ADR is ratified here, add the record under `decisions/` and update the table above.
4. When a gap is closed, remove its row and link the closing pull request in the commit message; when a new gap is found, open an issue first and cite it.
5. When a register entry, flow or contract row in the organisation design changes, re-check the traceability table.
6. The older design notes listed above stay until a maintainer acts on the verdicts; this set does not edit them.

## Gap tracking

The gaps in this set that no existing backlog item covered are tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (one checklist; P1 gaps have their own linked issues). Organisation-level gaps found in the first pass became backlog items EI27 to EI35 in the [ecosystem backlog](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/backlog/ecosystem-backlog.yaml). Gaps found in the second pass (2026-12-16, design-flow traceability) are in the "Second pass" section of [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104); those whose fix belongs in the organisation design are tracked there by EI36 to EI40 in the [ecosystem backlog](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/backlog/ecosystem-backlog.yaml) or by open decisions OD-13 to OD-16 ([open decisions](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/open-decisions.md)).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| No ADR directory: no reference records for ADR-203 and ADR-207 and no local ADR log | No `decisions/` or `docs/adr/` directory at ae9714e; adoption map "Architecture documents" column | [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) |
| Compliance and production claims without evidence (EIPC-02) | `docs/compliance/`, `docs/qms/quality_management_system.md`, `docs/book/book.md` "Standards Compliance", "Standards" in [SECURITY.md](../../SECURITY.md), "Production Release" entries in [CHANGELOG.md](../../CHANGELOG.md), GitHub releases v1.0.0 "Production Release" and v1.4.0 "Production Ready" | EI16 ([.github#57](https://github.com/embeddedos-org/.github/issues/57)) |
| Version identifiers disagree across the repository, and the binaries carry none | [Makefile](../../Makefile) `VERSION ?= 0.2.0`; [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) `VERSION 1.0.0`; [CITATION.cff](../../CITATION.cff) `3.0.0`; [SECURITY.md](../../SECURITY.md) supports `0.1.x`; `-X main.version=` in the Makefile and in [release.yml](../../.github/workflows/release.yml) names a symbol that no `cmd/` package declares | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104), EI35 ([eOffice#142](https://github.com/embeddedos-org/eOffice/issues/142)) |
| `docs/use-cases.md` §1 shows eIPC intents driving motors, which conflicts with the ADR-207 control path | [docs/use-cases.md](../use-cases.md) §1 "drives motors"; ADR-207 clause 2; flow F09, flow F28 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| In-repository documents place agent tool-registration requirements on eIPC; the design places tool registries with the Agent/MCP cluster | [docs/tool-registration-allowlist.md](../tool-registration-allowlist.md), [docs/mcp-attack-classes-ipc.md](../mcp-attack-classes-ipc.md); component catalog "Agent/MCP"; EC14; flow F13 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Capability and performance claims without evidence ("per-tenant isolation", latency figures) | [llms.txt](../../llms.txt); [docs/performance.md](../performance.md) "Transport Performance Comparison"; [docs/benchmarks.md](../benchmarks.md); ADR-207 clause 10 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (related EI16) |
| Register entries G12 and A12 (IPC service registry) are only partly implemented and no backlog item carries them | [services/registry/registry.go](../../services/registry/registry.go); capability register G12, A12, S2-11, S2-20 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (detail in [COMPONENT-DESIGN.md](COMPONENT-DESIGN.md#gaps)) |
| Register entry E03 names an "eIPC/eFlow/eDB trace contract" that the contract index does not contain | Capability register E03, S2-25; contract index EC01 to EC19; [protocol/header.go](../../protocol/header.go) | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (detail in [DATA-FLOW.md](DATA-FLOW.md#gaps)) |
| Register entry D07 (streaming: overload per data class, loss and freshness record) is only partly implemented and no backlog item carries it | [transport/shm/shm.go](../../transport/shm/shm.go), [core/events.go](../../core/events.go); capability register D07, S2-18 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (detail in [DATA-FLOW.md](DATA-FLOW.md#gaps)) |
| The tensor descriptor format eIPC produces has no contract-index row | [protocol/tensor.go](../../protocol/tensor.go); contract index; flow F04, flow F14 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (detail in [DATA-FLOW.md](DATA-FLOW.md#gaps)) |
| The flow matrix and runtime diagrams do not name eIPC, or any binding, for the "local IPC" flows | flow F06, flow F07, flow F08, flow F14 `transport_candidate`; `diagrams/06-runtime.mmd`; `baseline/diagrams/04-daemon-readiness.mmd` | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (detail in [SYSTEM-OVERVIEW.md](SYSTEM-OVERVIEW.md#gaps)) |
| No negative tests for the forbidden flows eIPC must deny, and no backlog item carries the stage 10 forbidden-flow test lane | End-to-end flow stage 10 "Evidence and CI lane"; no test in the repository is named for flows F28 to F34 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (detail in [SECURITY-ARCHITECTURE.md](SECURITY-ARCHITECTURE.md#gaps-that-are-not-security-findings)) |
