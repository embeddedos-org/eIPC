# eIPC: execution flow

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Entry points

| Entry point | Kind | Path | Notes |
| --- | --- | --- | --- |
| `eipc-server [addr]` | Service start | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) | Listen address from the first argument or `EIPC_LISTEN_ADDR` (default `127.0.0.1:9090`, [config/config.go](../../config/config.go)); refuses to start without an HMAC key of at least 32 bytes |
| `eipc-client [addr]` | CLI | [cmd/eipc-client/main.go](../../cmd/eipc-client/main.go) | Reference client; authenticates as `nia.min`, sends an `intent` and a `heartbeat` |
| `eipc-cli send`, `listen`, `ping` | CLI | [cmd/eipc-cli/main.go](../../cmd/eipc-cli/main.go) | Debugging tool; needs `EIPC_HMAC_KEY` |
| `go run ./server/`, `go run ./client/` | Example | [examples/hello-eipc/README.md](../../examples/hello-eipc/README.md) | Uses a built-in demo key |
| Go library calls | Library | `core.NewClientEndpoint`, `core.NewServerEndpoint`, `core.NewRouter`, `core.AttachTensor` in [core/](../../core/endpoint.go); `tcp.New`, `unix.New`, `shm.NewRingBuffer` in [transport/](../../transport/tcp/tcp.go) | Embedding applications own their own process lifecycle |
| C library calls | Library | `eipc_client_*`, `eipc_server_*`, `eipc_easy_*` in [sdk/c/include/eipc.h](../../sdk/c/include/eipc.h), [sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h) | Static libraries |
| `make build`, `make build-all`, `make build-cli`, `make test`, `make bench` | Developer build | [Makefile](../../Makefile) | `build-all` cross-compiles server and client only |
| `python3 run_all_tests.py` | Script | [run_all_tests.py](../../run_all_tests.py) | Runs the Python scripts; not eIPC evidence |

## Main sequences

### Reference server start-up and connection handling

```mermaid
sequenceDiagram
    participant Main as eipc-server main
    participant Cfg as config
    participant TCP as tcp.Transport
    participant Conn as connection goroutine
    Main->>Cfg: LoadListenAddr, LoadHMACKey, LoadSessionTTL, LoadMaxConnections
    Main->>Main: authenticator, capability checker, audit logger, health, registry, router handlers
    Main->>TCP: SetupTLSFromEnv, Listen(addr)
    loop accept
        TCP-->>Main: Accept()
        alt below EIPC_MAX_CONNECTIONS
            Main->>Conn: handleConnection
        else limit reached
            Main->>Main: audit connection limit exceeded, close
        end
    end
    Note over Main: background session cleanup every 5 min, SIGINT closes listener and exits
```

### Handshake and message loop

```mermaid
sequenceDiagram
    participant C as Client
    participant S as ServerEndpoint (eipc-server)
    participant A as auth.Authenticator
    participant R as Router
    C->>S: auth (service_id)
    S->>A: CreateChallenge(service_id)
    S-->>C: challenge (nonce)
    C->>S: auth_response (HMAC over nonce)
    S->>A: VerifyResponse
    A-->>S: PeerIdentity (session token, capabilities)
    S->>S: BindPeer, audit accepted
    S-->>C: auth_response (result)
    loop until close, idle timeout or session expiry
        S->>S: SetReadDeadline(now + 5 min), Receive
        S->>S: session expiry check, ValidateCapability
        alt capability not granted
            S-->>C: ack with status error (connection kept)
        else granted
            S->>R: DispatchFor(msg, bound peer)
            R-->>S: response or error
            S-->>C: response, or ack with status error
        end
    end
```

Both sequences follow [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) (`main`, `handleConnection`) and [security/auth/identity.go](../../security/auth/identity.go). The whole handshake must finish within 10 seconds or the connection is closed.

### Handlers registered by the reference server

| Message type | Handler behaviour | Response |
| --- | --- | --- |
| `intent` | Decode `IntentEvent`, check the message capability against action `ui.cursor.move` with `capability.Checker.Check`, write an audit entry | `ack` with `status: "ok"` at priority P0 |
| `heartbeat` | Decode `HeartbeatEvent`; record liveness under the envelope `Source` (a different `service` field in the payload is logged and ignored) | none |
| `chat` | Decode `ChatRequestEvent`, audit, build a `ChatResponseEvent` whose text is "[EIPC] Chat received: " plus the prompt (TODO: forward to the eAI agent loop) | `chat` response at P1 |
| `complete` | Decode `CompleteRequestEvent`, audit, echo | `complete` response at P1 |

Source: `router.Handle` calls in [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go). Other message types have no handler; `Router.Dispatch` returns no response and no error for them, so nothing is sent back ([core/router.go](../../core/router.go)).

### Library: batch dispatch and tensor attach

```mermaid
sequenceDiagram
    participant App as Embedding application
    participant RT as core.Router
    participant TM as core.AttachTensor
    participant EP as ClientEndpoint
    App->>RT: DispatchBatchFor(messages, peer)
    RT->>RT: ValidateMessage per message, heap by (priority, arrival index)
    RT-->>App: []DispatchResult in priority order
    App->>TM: AttachTensor(descriptor)
    TM->>TM: Validate, MessagePayload
    TM-->>App: Message (Capability = first claim)
    App->>EP: Send(message)
```

Sources: [core/router.go](../../core/router.go), [core/tensor_message.go](../../core/tensor_message.go), [protocol/tensor_message.go](../../protocol/tensor_message.go).

## Build, test and release flow

Every workflow file and every job at ae9714e:

| Workflow file | Trigger | Jobs and commands | Allowlisted file |
| --- | --- | --- | --- |
| [ci.yml](../../.github/workflows/ci.yml) | push to `master` and `v*` tags; pull requests to `master` | `test` on `ubuntu-22.04`, `windows-2022`, `macos-latest`: `go build ./...`, `go vet ./...`, `gofmt -l .`, `go test -race -count=1 ./...`. `c-tests`: `cmake -S sdk/c -B build -DCMAKE_BUILD_TYPE=Debug -DBUILD_TESTING=ON`, `cmake --build build`, `ctest --test-dir build --output-on-failure`. `cross` (needs `test`): `make build-all`, upload `eipc-binaries`. `release` (needs `test`, `cross`; tags only): `make build-all VERSION=<tag>`, tarballs, `softprops/action-gh-release` | Yes |
| [release.yml](../../.github/workflows/release.yml) | `v*.*.*` tags | `test`: `go test -race -v ./...`. `build`: 9 GOOS/GOARCH pairs, `CGO_ENABLED=0`, `go build -trimpath -ldflags "-s -w -X main.version=…"` for the three binaries, tar or zip. `package-debrpm`: `fpm` deb and rpm. `release`: `sha256sum` to `SHA256SUMS.txt`, `cyclonedx-gomod`, `anchore/sbom-action` (SPDX), `cosign sign-blob --bundle`, optional GPG, `gh release create` or update, `softprops/action-gh-release` | Yes |
| [codeql.yml](../../.github/workflows/codeql.yml) | push and pull request to `main`, `master`, `develop`; weekly | `analyze`: CodeQL init, autobuild, analyze for Go | Yes |
| [scorecard.yml](../../.github/workflows/scorecard.yml) | weekly, push to `main`/`master`, dispatch | `analysis`: OSSF Scorecard, SARIF upload | Yes |
| [nightly.yml](../../.github/workflows/nightly.yml) | daily 02:00 UTC, dispatch | `test` on three OSes: build, `go test -race -v`, vet; `report` prints "Nightly Regression Report — EIPC" | No (cron jobs belong in `scheduled.yml`) |
| [weekly.yml](../../.github/workflows/weekly.yml) | Mondays 06:00 UTC, dispatch | `full-test` on three OSes; `vulnerability-check`: `govulncheck ./...`; `report` | No (`scheduled.yml`) |
| [simulation-test.yml](../../.github/workflows/simulation-test.yml) | daily, dispatch | `simulate`, `cross-platform`, `sanity-gate` ("EoSim CLI Validation Results — EIPC"); EoSim only | No |
| [qemu-test.yml](../../.github/workflows/qemu-test.yml) | daily, dispatch | `simulate`, `cross-platform-verify`, `sanity-gate`; EoSim only | No |
| [eosim-sanity.yml](../../.github/workflows/eosim-sanity.yml) | daily 04:00 UTC, dispatch | `install-validate` (3 OSes × Python 3.10–3.12), `nested-simulation`, `nested-guest-install`, `windows-sanity`, `macos-sanity`, `sanity-gate`; EoSim only | No |
| [sync-release-branch.yml](../../.github/workflows/sync-release-branch.yml) | version tags | `sync`: force-pushes the tag commit to `refs/heads/release` | No (belongs in `release.yml`) |
| [book-build.yml](../../.github/workflows/book-build.yml) | push and pull request on `docs/book/**` or the workflow; `v*` tags; release; dispatch | `validate`, `build-pdf` (pandoc 3.6.1, Eisvogel 3.4.0), `attach-to-release`, `dev-release`, `summary` | No (belongs in `docs.yml`) |
| [video-build.yml](../../.github/workflows/video-build.yml) | push to `promo/**`; release published | `render-video` (`manim render`) | No (`docs.yml`) |
| [deploy-pages.yml](../../.github/workflows/deploy-pages.yml) | push to `docs/site/**`; dispatch | `deploy`: GitHub Pages | No (`docs.yml`) |
| [auto-assign.yml](../../.github/workflows/auto-assign.yml) | pull request opened | `assign` | No (belongs in `pr-policy.yml`) |
| [linked-issue.yml](../../.github/workflows/linked-issue.yml) | pull request opened, edited, reopened, synchronize | `policy`: organisation `linked-issue-policy.yml` at a pinned commit | No (`pr-policy.yml`) |

The allowlist (`ci.yml`, `pr-policy.yml`, `codeql.yml`, `scorecard.yml`, `scheduled.yml`, `release.yml`, `docs.yml`) is `governance/workflows.json` in `embeddedos-org/.github`. This repository has 15 workflow files; 4 are on the allowlist. `ci.yml` does not call the organisation workflow guard or the approval gate.

```mermaid
flowchart LR
    PR["Pull request to master"] --> CI["ci.yml: test, c-tests, cross"]
    PUSH["Push to master"] --> CI
    TAG["Tag v*"] --> CIREL["ci.yml release job"]
    TAG --> REL["release.yml: test, build, deb/rpm, sign, SBOM, release"]
    TAG --> SYNC["sync-release-branch.yml"]
    CIREL --> GHR["GitHub release"]
    REL --> GHR
    CRON["Schedules"] --> SCHED["nightly, weekly (eIPC code); simulation, qemu, eosim-sanity (EoSim only)"]
```

## Place in the build DAG (diagram 05)

`diagrams/05-build-dag.mmd` is the organisation build plan. eIPC is a host component, so it does not enter through HSI, firmware or hardware nodes.

| DAG node | What it means for eIPC | eIPC today |
| --- | --- | --- |
| RES "Resolve project + target + exact lock" | embeddedos-stack resolves an exact eIPC tag | Two different pins (v0.1.0 and v3.0.0; OD-2, EI01) |
| ENV "Pinned host, tools and SDK" | Go 1.26.10, CMake, C11 compiler, release tools | Go pinned; two tools at `@latest` ([DEPENDENCY-GRAPH.md](DEPENDENCY-GRAPH.md)) |
| OS "Linux image, optional profile" | `eipc-server` as an optional Z2 unit of the gateway image (`architecture.md` §5.1) | No image recipe; [Dockerfile](../../Dockerfile) is unused |
| VERIFY "Declared test suites + artifact manifests" | `go test`, `ctest`, negative tests for G3 | Suites exist; no artifact manifest (EC07) |
| REL "Release candidate + SBOM + provenance" | Release candidate with SBOM | SBOMs and checksums in `release.yml`; no provenance attestation |
| APPROVE "Independent review and signature" | Independent signer (flows F24, F25) | Keyless signing inside the release job (EI27) |
| LOCK "Published release + exact compatibility record" | eIPC entry in the stack lock | Not produced by this repository |

```mermaid
flowchart LR
    RES["RES: stack lock resolves eIPC tag"] --> ENV["ENV: Go 1.26.10, CMake, C11"]
    ENV --> BUILD["eIPC: go build, cmake (ci.yml, release.yml)"]
    BUILD --> VERIFY["VERIFY: go test -race, ctest (Debug)"]
    VERIFY --> REL["REL: archives, SHA256SUMS, CycloneDX, SPDX"]
    REL --> APPROVE["APPROVE: target independent signer; today cosign keyless in release job"]
    APPROVE --> LOCK["LOCK: embeddedos-stack (not this repo)"]
```

## Place in the update and feedback loop (diagram 07)

`diagrams/07-update-feedback.mmd` applies to eIPC through its change path, not through device update: eIPC is not an update agent and must not carry maintenance activation (flow F30).

| Loop node | eIPC today |
| --- | --- |
| INC, ISSUE "Triage + issue + org ADR + change-impact analysis" | Issues with a linked-issue policy ([linked-issue.yml](../../.github/workflows/linked-issue.yml)); no local ADR log |
| TEST "Build, affected tests and evidence in allowlisted workflows" | `ci.yml` builds and tests; 11 workflow files are outside the allowlist ([eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101)) |
| APPROVE "Approving review + release signature" | CODEOWNERS review rule; PR CI does not wait for an approval gate; release signature in `release.yml` |
| STAGE to COMMIT | Not applicable (no device staging in this repository) |

## Place in the qualification lanes (diagram 08)

| Lane node | eIPC part |
| --- | --- |
| E0 "G0: inventory, contracts, ownership, security track EI15, claims EI16" | This document set (inventory, contracts, owners); claims cleanup EIPC-02 (EI16); EI15 admission |
| E2 "G3-G4: identity, link, lifecycle" | G3 qualification of eIPC with eSec, eNet, eos and eDB (`architecture.md` §12.1: authenticated peers and capabilities, replay and freshness, offline, outbox and restart, correct result semantics; evidence "TBD"); roadmap track T13 |
| G5 "real AI, AI profile only" | Tensor descriptor transport only if the AI profile selects it |
| B0 to B4, X1 to X4 | Not applicable |

```mermaid
flowchart LR
    E0["E0 G0: this set, EI16 claims, EI15 admission"] --> E2["E2 G3: authenticated peers, replay and freshness, outbox and restart, result semantics"]
    E2 --> G5["G5 (AI profile only): tensor descriptor path"]
    E2 --> G6["G6 pilot"]
```

## Place in the end-to-end flow

| Stage | What the flow asks of eIPC or of every owning repository | eIPC today |
| --- | --- | --- |
| 4 Native build, 5 Verification | Owning repositories build and test in their `ci.yml`; typed receipts | `ci.yml` builds and tests Go and C separately; logs only |
| 6 Composition | embeddedos-stack locks and profiles pin the component | Two pins in embeddedos-stack (OD-2) |
| 7 Release | Signing and evidence lanes only in allowlisted files (ADR-205 clause 8) | Two tag-triggered release paths (`ci.yml` `release` job and `release.yml`) |
| 9 Deploy | eIPC provides host messaging; EC10 bound to eIPC `protocol/*.go` for framing; `eipc-server` "has no test coverage and is an unqualified demo binary (EI09)" | `cmd/eipc-server` has no test file |
| 10 Operate | eIPC and eNet carry runtime messages; negative tests for every forbidden flow F28 to F34 and for replay, stale epoch and unknown outcome in the owner's `ci.yml` (jobs TBD) | Replay tests exist ([security/replay/tracker_test.go](../../security/replay/tracker_test.go), [tests/security_test.go](../../tests/security_test.go)); no epoch, outcome-state or forbidden-flow tests |
| 12 Feedback and change | False compliance documents fixed (EIPC-02, EI16) | `docs/compliance/` unchanged |

## Current state

- The reference server is the only long-running process in the repository; the services run inside it or inside an embedding application.
- CI runs on push and pull request without an approval gate; release artifacts are produced by two different workflow files on tag push.
- The scheduled EoSim workflows report pass or fail for EoSim platform runs, not for eIPC.
- `nightly.yml` and `weekly.yml` repeat the `ci.yml` Go test on a schedule; they are the only scheduled jobs that run eIPC code.

## Target state (v10.2.1)

- **Allowlisted workflows only.** Jobs move into `ci.yml`, `pr-policy.yml`, `scheduled.yml`, `release.yml` and `docs.yml` without being dropped; `ci.yml` calls the workflow guard and pull-request CI/CD waits for an approving review (organisation workflow policy; [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101)).
- **One release path.** Signing and evidence lanes run only in `release.yml` (ADR-205 clause 8; EI27); the signature comes from the independent-signer lane (flows F24, F25).
- **Stage 9 and 10 evidence.** `eipc-server` gets readiness and negative tests in `ci.yml` before it is offered as an optional Z2 unit (end-to-end flow stage 9; EI09); negative tests for the forbidden flows eIPC must deny run in `ci.yml` (stage 10).
- **Only eIPC evidence counts for eIPC.** Jobs that do not build or run eIPC code are not reported as eIPC validation (ADR-208).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| 11 workflow files are outside the allowlist; `ci.yml` has no workflow guard or approval gate | [.github/workflows/](../../.github/workflows/ci.yml) (15 files); `governance/workflows.json` in `embeddedos-org/.github` | [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101) |
| Two tag-triggered release paths create GitHub releases | `release` job in [ci.yml](../../.github/workflows/ci.yml); [release.yml](../../.github/workflows/release.yml); ADR-205 clause 8 | EI27 ([.github#60](https://github.com/embeddedos-org/.github/issues/60)); [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101) |
| `eipc-server` has no readiness or negative tests | No test file in `cmd/eipc-server/`; end-to-end flow stage 9 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Scheduled EoSim workflows do not exercise eIPC but run under eIPC's name ("EoSim CLI Validation Results — EIPC") | [simulation-test.yml](../../.github/workflows/simulation-test.yml) `sanity-gate` job; ADR-208 | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| No negative tests for the forbidden flows in `ci.yml` (stage 10 evidence lane), and no backlog item carries that lane | End-to-end flow stage 10 "Evidence and CI lane"; no test named for flows F28 to F34 | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (see [SECURITY-ARCHITECTURE.md](SECURITY-ARCHITECTURE.md#gaps-that-are-not-security-findings)) |
