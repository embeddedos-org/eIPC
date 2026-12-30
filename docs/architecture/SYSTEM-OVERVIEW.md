# eIPC: system overview

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Purpose and scope

eIPC provides authenticated message exchange between processes. The repository contains:

- a Go library: message envelope, endpoints and router ([core/](../../core/endpoint.go)), wire frame, codec and zero-copy tensor descriptors ([protocol/](../../protocol/frame.go)), transports ([transport/](../../transport/transport.go)), security helpers ([security/](../../security/integrity/hmac.go)) and five in-process services ([services/](../../services/broker/broker.go));
- environment-based configuration ([config/config.go](../../config/config.go));
- three binaries: `eipc-server` ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)), `eipc-client` ([cmd/eipc-client/main.go](../../cmd/eipc-client/main.go)) and the `eipc-cli` debugging tool ([cmd/eipc-cli/main.go](../../cmd/eipc-cli/main.go));
- a C11 SDK with static libraries `eipc_c` and `eipc_easy` ([sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt));
- a minimal example ([examples/hello-eipc/README.md](../../examples/hello-eipc/README.md));
- repository-level Go test suites and Python scripts ([tests/](../../tests/integration_test.go));
- a documentation collection, a book, a product page and generated media ([docs/](../architecture.md), [promo/](../../promo/promo_scene.py)).

The Go code is 5,362 non-test lines across 36 files and the C SDK 2,675 lines across 12 source and header files (`wc -l` at ae9714e, examples excluded); the largest files are [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) (701 lines) and [sdk/c/src/eipc_json.c](../../sdk/c/src/eipc_json.c) (531 lines).

In the organisation design eIPC owns peer-authenticated host messaging and suitable bindings (`architecture.md` §2), is the implementation home of the catalog cluster "eIPC and broker" together with upstream Mosquitto ([component catalog](https://github.com/embeddedos-org/.github/blob/master/docs/ecosystem/baseline/component-catalog.md)), owns or co-owns register entries G12, A12, E03, D07 and I03 ([README.md](README.md#design-flow-traceability)), and is the interim framing authority for contract EC10 (ADR-203 clause 4).

## Out of scope

From the organisation design and the repository itself:

- Physical control permission. Transport authentication alone never grants permission to drive an actuator (`architecture.md` §2, ADR-207 clause 2, flow F28).
- An MCU Go daemon (`architecture.md` §2). MCU-to-host links use a selected authenticated link, MQTT or CAN adapter (`architecture.md` §5.2), and devices speak MQTT through `eos/net` (ADR-207 clause 6). eIPC has no MQTT code ([go.mod](../../go.mod) has no dependencies).
- Identity, policy and audit authority for EoS profiles; the target owner is eSec in Z1 (ADR-207 clause 3). Whether the eIPC policy and audit services stay transport-local is open under EI21.
- Durable event storage and provenance; the target owner is eDB (ADR-207 clause 3).
- Model admission and the tensor runtime; the target owner is eAI (ADR-207 clause 3). eIPC carries only the descriptor that names a tensor ([protocol/tensor.go](../../protocol/tensor.go)).
- Cross-process shared memory. `transport/shm` is an in-process ring buffer ([transport/shm/shm.go](../../transport/shm/shm.go), [README.md](../../README.md)); the mmap-backed views are "phase 3" in [docs/track1/tensor-transport.md](../track1/tensor-transport.md).
- Windows named pipes. `transport/windows` exposes a pipe-style API over TCP `host:port` ([transport/windows/pipe.go](../../transport/windows/pipe.go), [README.md](../../README.md)).

## Context diagram

```mermaid
flowchart TB
    subgraph host["Same host (current scope)"]
        SRV["eipc-server (reference/demo binary)"]
        CLI["eipc-client / eipc-cli"]
        LIB["Go library: core, protocol, transport, security, services"]
        CSDK["C SDK: eipc_c, eipc_easy"]
    end
    ENI["eNI (optional C SDK use)"]
    EAI["eAI (optional C SDK use; dtype values mirrored)"]
    STACK["embeddedos-stack eai-edge profile"]
    EBUILD["ebuild layers/eipc (vendored copy)"]
    ESEC["eSec (target owner of policy, identity, audit)"]
    EDB["eDB (target owner of events, provenance)"]
    GW["Gateway units (EC10 producers)"]
    CLI -- "TCP or TLS frames" --> SRV
    SRV --> LIB
    CSDK -- "same wire format" --> SRV
    ENI -.-> CSDK
    EAI -.-> CSDK
    EAI -. "TensorDtype = eai_dtype_t" .-> LIB
    STACK -- "pins a tag" --> LIB
    EBUILD -. "copy, no pin" .-> LIB
    GW -. "EC10 envelope (target)" .-> LIB
    LIB -. "EI21 decision" .-> ESEC
    LIB -. "EI21 decision" .-> EDB
```

Consumers outside this repository were observed in `origin/master` checkouts of embeddedos-stack (bf799e0), eNI (8d4eb23), eAI (f90c374) and ebuild (d30ae52) on 2026-12-15; details are in [DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md). The `TensorDtype` values mirror eAI's `eai_dtype_t` according to the comment in [protocol/tensor.go](../../protocol/tensor.go); the eAI side was not re-read for this pass.

## Place in the runtime design

The organisation runtime diagram (`diagrams/06-runtime.mmd`) and the baseline system and daemon-readiness diagrams (`baseline/diagrams/01-system.mmd`, `04-daemon-readiness.mmd`) have no eIPC node. The places where the design text puts eIPC are mapped below onto the units those diagrams do show. The diagram is a target placement, not current state.

```mermaid
flowchart TB
    subgraph Z2["Z2 local services (gateway)"]
        API["eos-apid (operator API)"]
        WF["durable workflow"]
        DEVD["eos-deviced"]
        AID["eos-aid manager"]
        EIPCS["eipc-server (optional unit, architecture.md 5.1)"]
    end
    subgraph Z1["Z1 trust"]
        TRUSTD["eos-trustd"]
        AUDITD["eos-auditd"]
    end
    subgraph Z3["Z3 workers"]
        MW["model worker"]
    end
    API -- "flow F06 local IPC (candidate: eIPC)" --> TRUSTD
    WF -- "flow F07 local IPC (candidate: eIPC)" --> TRUSTD
    WF -- "flow F08 scoped local IPC (candidate: eIPC)" --> DEVD
    AID -- "flow F14 restricted worker IPC (candidate: tensor descriptor)" --> MW
    EIPCS -. "flow F17 audit producer (target sink)" .-> AUDITD
```

"Candidate" means that `architecture.md` §5.2 names "Unix socket or eIPC" for same-host processes, while the flow matrix names only "local IPC" for these rows. No design file selects eIPC for any of them (gap below).

## Deployment or build targets

| Target | How it is built | Where defined |
| --- | --- | --- |
| Go library | `go build ./...` (Go 1.26.10) | [go.mod](../../go.mod), `test` job in [.github/workflows/ci.yml](../../.github/workflows/ci.yml) |
| Host binaries `eipc-server`, `eipc-client` | `make build` | [Makefile](../../Makefile) |
| `eipc-cli` | `make build-cli` | [Makefile](../../Makefile) |
| Cross-compiled binaries | `make build-all`: `eipc-server` and `eipc-client` for linux amd64/arm64/armv7, darwin amd64/arm64, windows amd64/arm64 (no `eipc-cli`) | [Makefile](../../Makefile), `cross` job in `ci.yml` |
| Release archives | All three binaries with `CGO_ENABLED=0` for linux amd64/arm64/arm/riscv64, darwin amd64/arm64, windows amd64/arm64, freebsd amd64; deb and rpm for Linux | `build` and `package-debrpm` jobs in [.github/workflows/release.yml](../../.github/workflows/release.yml) |
| C SDK static libraries | CMake 3.14+, C11; installable CMake package `eipc::eipc`, `eipc::easy` (skipped with `EIPC_SKIP_INSTALL`) | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) |
| API documentation | Doxygen over Go and C sources to `docs/api` (no workflow runs it) | [Doxyfile](../../Doxyfile) |
| Documentation site | MkDocs configuration (no workflow builds it); `deploy-pages.yml` publishes `docs/site/` instead | [mkdocs.yml](../../mkdocs.yml), [deploy-pages.yml](../../.github/workflows/deploy-pages.yml) |
| Container image | Not built by any workflow. [Dockerfile](../../Dockerfile) configures a CMake tree at the repository root, which has no `CMakeLists.txt` | Not verified as a deliverable |

No hardware target is built or tested by this repository. A comment in [sdk/c/include/eipc_types.h](../../sdk/c/include/eipc_types.h) says the SDK "cross-compiles for ARM Cortex-M4"; no workflow builds it for that target, so this is not verified.

## Current state

- The Go library, the three binaries and the C SDK exist and are built and tested by the `test`, `c-tests` and `cross` jobs of [ci.yml](../../.github/workflows/ci.yml). This set does not record a CI result; "builds and passes" is not verified here.
- Go tests exist in every library package except `transport/windows`; of the binaries and examples, `cmd/eipc-server` and `examples/hello-eipc` have none (for example [core/endpoint_test.go](../../core/endpoint_test.go), [protocol/fuzz_test.go](../../protocol/fuzz_test.go), [security/integrity/fuzz_test.go](../../security/integrity/fuzz_test.go)), plus integration, security and stress suites ([tests/integration_test.go](../../tests/integration_test.go), [tests/security_test.go](../../tests/security_test.go), [tests/stress_test.go](../../tests/stress_test.go)). C SDK tests are registered in [sdk/c/tests/CMakeLists.txt](../../sdk/c/tests/CMakeLists.txt).
- `cmd/eipc-client` and `cmd/eipc-cli` have one test file each ([cmd/eipc-client/main_test.go](../../cmd/eipc-client/main_test.go), [cmd/eipc-cli/main_test.go](../../cmd/eipc-cli/main_test.go)).
- The reference server's `chat` and `complete` handlers return an echo acknowledgement and carry a TODO to forward to an agent loop ([cmd/eipc-server/main.go](../../cmd/eipc-server/main.go)); its service and capability tables are an example for NIA, AIL and eBot clients ([README.md](../../README.md)). Those client names do not appear in the organisation glossary.
- The Python scripts under `tests/unit`, `tests/functional`, `tests/performance` and `tests/simulation` do not exercise the Go or C code ([README.md](../../README.md), "Test").
- Older design notes exist and are reconciled in [README.md](README.md#in-repository-design-documents-and-local-adrs): [docs/architecture.md](../architecture.md) describes eIPC as an ENI-to-EAI framework; [docs/use-cases.md](../use-cases.md) §1 places eIPC on a motor-control path.
- The Phase 1 audit reports false compliance claims in eIPC (EIPC-02). Compliance statements in the repository are in `docs/compliance/`, `docs/qms/` and the "Standards Compliance" section of `docs/book/book.md`. This set does not rely on them.
- `docs/manifest.json` describes eIPC as middleware with message queues, semaphores, remote procedure calls, DDS/RTPS support, multi-core SMP IPC, C++ and an ARM Cortex-M static library, depending on eos. The code does not show these features: there are no C++ sources, no DDS/RTPS code, no Cortex-M build in any workflow, and [go.mod](../../go.mod) has no dependencies. These manifest statements are not verified.

## Target state (v10.2.1)

- **Host messaging only.** eIPC serves the "same host processes" path of the communication matrix: peer and session authentication, scoped operation, bounded framing, replay and resource protection (`architecture.md` §5.2). Whether the TCP/TLS transport is used across hosts gets a zone or "outside every profile" (EI30).
- **EC10 framing authority (interim).** Until OD-4 names a permanent home, eIPC holds the runtime framing for EC10; the envelope carries identity, epoch, sequence, timestamp and clock uncertainty, freshness, units, quality, command and result ID, capability, and MQTT expiry and correlation (contract index; EI09).
- **Register responsibilities.** The IPC service registry resolves a service instance and protocol version, authenticates the peer and handles stale entries (G12, A12); a correlation ID crosses event, task, policy and action outcome (E03); streams bound buffers per data class and record loss and freshness (D07); the gateway bridge (I03) is qualified at G3 for the local gateway only.
- **`eipc-server` labelled a demo.** It is an optional Z2 unit and an unqualified demo binary until EI09 (G3) qualifies it (`architecture.md` §5.1; adoption map).
- **Service boundaries recorded.** For broker, registry, health, policy and audit, eIPC records whether each stays transport-local or moves to eSec or eDB, and moves the ones that move, with tests (EI21, EI09).
- **C SDK parity.** The C SDK reaches parity with the Go implementation in test coverage and interoperability (adoption map).
- **Claims match evidence.** The compliance documents are corrected or removed (EIPC-02, EI16).
- **G3 readiness.** Beta maturity is the proposed minimum for IPC components at G3, and every profile component must pass the EI15 admission check (`architecture.md` §11).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| `eipc-server` is not labelled a demo; it has no tests and its chat and complete handlers are echo stubs | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) (TODO in the chat handler); no `cmd/eipc-server/*_test.go`; [README.md](../../README.md) calls it the "reference server"; `architecture.md` §5.1 "Unqualified demo binary" | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)); adoption step in [eIPC#103](https://github.com/embeddedos-org/eIPC/issues/103) |
| Scope of cross-host use is undecided: the design places eIPC on the same-host path only, while the repository ships a TCP/TLS transport and the eai-edge manifest calls eIPC an "inter-device transport" | [transport/tcp/tcp.go](../../transport/tcp/tcp.go), [transport/tcp/tls_config.go](../../transport/tcp/tls_config.go); `architecture.md` §5.2 ("Same host processes"); embeddedos-stack `manifests/eai-edge.yml` (bf799e0) | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104); EI30 ([.github#62](https://github.com/embeddedos-org/.github/issues/62)) |
| The flow matrix names "local IPC", "scoped local IPC" and "restricted worker IPC" for flows F06, F07, F08 and F14 without naming eIPC or any other binding, and the runtime diagrams show no eIPC node or optional `eipc-server` unit, although `architecture.md` §5.1 and §5.2 do | `baseline/flow-matrix.csv` column `transport_candidate`; `diagrams/06-runtime.mmd`; `baseline/diagrams/01-system.mmd`; `baseline/diagrams/04-daemon-readiness.mmd` | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Container image is not a working deliverable: the Dockerfile builds a CMake tree that does not exist at the root and suppresses failures, and no workflow uses it | [Dockerfile](../../Dockerfile) (`cmake -B build ... \|\| true`); no workflow under `.github/workflows/` references it | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Older design notes describe a narrower ENI-to-EAI scope and are not linked to this set | [docs/architecture.md](../architecture.md) "Overview" | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Compliance claims without evidence (EIPC-02) | `docs/compliance/`, `docs/qms/quality_management_system.md`, `docs/book/book.md` "Standards Compliance" | EI16 ([.github#57](https://github.com/embeddedos-org/.github/issues/57)) |
| Feature claims in the docs manifest that the code does not show (message queues, semaphores, RPC, DDS/RTPS, SMP, C++, Cortex-M static library, eos dependency) | `docs/manifest.json` eIPC entry; no `*.cpp` or `*.hpp` files; no Cortex-M job under `.github/workflows/`; [go.mod](../../go.mod) | EI16 ([.github#57](https://github.com/embeddedos-org/.github/issues/57)) |
