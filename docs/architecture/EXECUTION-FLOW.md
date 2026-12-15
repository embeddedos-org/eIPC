# eIPC: execution flow

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Entry points

| Entry point | Kind | Path | Notes |
| --- | --- | --- | --- |
| `eipc-server [addr]` | Service start | [cmd/eipc-server/main.go](../../cmd/eipc-server/main.go) | Listen address from the first argument or `EIPC_LISTEN_ADDR` (default `127.0.0.1:9090`, [config/config.go](../../config/config.go)); refuses to start without an HMAC key of at least 32 bytes |
| `eipc-client [addr]` | CLI | [cmd/eipc-client/main.go](../../cmd/eipc-client/main.go) | Reference client |
| `eipc-cli send`, `listen`, `ping` | CLI | [cmd/eipc-cli/main.go](../../cmd/eipc-cli/main.go) | Debugging tool |
| `go run ./server/`, `go run ./client/` | Example | [examples/hello-eipc/README.md](../../examples/hello-eipc/README.md) | Uses a built-in demo key |
| Go library calls | Library | `core.NewClientEndpoint`, `core.NewServerEndpoint`, `core.NewRouter` in [core/](../../core/endpoint.go); `tcp.New`, `unix.New` in [transport/](../../transport/tcp/tcp.go) | Embedding applications own their own process lifecycle |
| C library calls | Library | `eipc_client_*`, `eipc_server_*`, `eipc_easy_*` in [sdk/c/include/eipc.h](../../sdk/c/include/eipc.h), [sdk/c/include/eipc_easy.h](../../sdk/c/include/eipc_easy.h) | Static libraries |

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

## Build, test and release flow

| Workflow file | Trigger | Jobs | Allowlisted file |
| --- | --- | --- | --- |
| [ci.yml](../../.github/workflows/ci.yml) | push to `master` and `v*` tags; pull requests to `master` | `test` (build, vet, gofmt, `go test -race` on Ubuntu, Windows, macOS); `c-tests` (CMake Debug, `ctest`); `cross` (`make build-all`, artifact upload); `release` on `v*` tags (GitHub release with tarballs) | Yes |
| [release.yml](../../.github/workflows/release.yml) | `v*.*.*` tags | `test`; `build` (9 OS/arch pairs); `package-debrpm`; `release` (checksums, CycloneDX and SPDX SBOMs, cosign keyless signing, optional GPG, create or update GitHub release) | Yes |
| [codeql.yml](../../.github/workflows/codeql.yml) | push, pull request, weekly | CodeQL for Go | Yes |
| [scorecard.yml](../../.github/workflows/scorecard.yml) | schedule, push, dispatch | OSSF Scorecard, SARIF upload | Yes |
| [nightly.yml](../../.github/workflows/nightly.yml), [weekly.yml](../../.github/workflows/weekly.yml) | schedule | Go build, test, vet; weekly `govulncheck` | No (cron jobs belong in `scheduled.yml`) |
| [simulation-test.yml](../../.github/workflows/simulation-test.yml), [qemu-test.yml](../../.github/workflows/qemu-test.yml), [eosim-sanity.yml](../../.github/workflows/eosim-sanity.yml) | schedule, dispatch | EoSim platform smoke checks; no eIPC code is built or run | No |
| [sync-release-branch.yml](../../.github/workflows/sync-release-branch.yml) | version tags | Force-moves `release` branch to the tag | No (belongs in `release.yml`) |
| [book-build.yml](../../.github/workflows/book-build.yml), [video-build.yml](../../.github/workflows/video-build.yml), [deploy-pages.yml](../../.github/workflows/deploy-pages.yml) | push, release, dispatch | Book PDF, promo video, static product page | No (belong in `docs.yml`) |
| [auto-assign.yml](../../.github/workflows/auto-assign.yml), [linked-issue.yml](../../.github/workflows/linked-issue.yml) | pull request | Reviewer auto-assign; linked-issue policy | No (belong in `pr-policy.yml`) |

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
```

## Place in the end-to-end flow

| Stage | What the flow asks of eIPC or of every owning repository | eIPC today |
| --- | --- | --- |
| 4 Native build, 5 Verification | Owning repositories build and test in their `ci.yml` | `ci.yml` builds and tests Go and C separately |
| 7 Release | Signing and evidence lanes only in allowlisted files (ADR-205 clause 8) | Two tag-triggered release paths (`ci.yml` `release` job and `release.yml`) |
| 9 Deploy | eIPC provides host messaging; EC10 bound to eIPC `protocol/*.go` for framing; `eipc-server` "has no test coverage and is an unqualified demo binary (EI09)" | `cmd/eipc-server` has no test file |
| 10 Operate | eIPC and eNet carry runtime messages; negative tests for replay, stale epoch and unknown outcome in the owner's `ci.yml` (jobs TBD) | Replay tests exist ([security/replay/tracker_test.go](../../security/replay/tracker_test.go), [tests/security_test.go](../../tests/security_test.go)); no epoch or outcome-state tests, because those fields do not exist |
| 12 Feedback and change | False compliance documents fixed (EIPC-02, EI16) | `docs/compliance/` unchanged |

## Current state

- The reference server is the only long-running process in the repository; the services run inside it or inside an embedding application.
- CI runs on push and pull request without an approval gate; release artifacts are produced by two different workflow files on tag push.
- The scheduled EoSim workflows report pass or fail for EoSim platform runs, not for eIPC.

## Target state (v10.2.1)

- **Allowlisted workflows only.** Jobs move into `ci.yml`, `pr-policy.yml`, `scheduled.yml`, `release.yml` and `docs.yml` without being dropped; `ci.yml` calls the workflow guard and pull-request CI/CD waits for an approving review (organisation workflow policy; [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101)).
- **One release path.** Signing and evidence lanes run only in `release.yml` (ADR-205 clause 8).
- **Stage 9 and 10 evidence.** `eipc-server` gets readiness and negative tests in `ci.yml` before it is offered as an optional Z2 unit (end-to-end flow stage 9; EI09).
- **Only eIPC evidence counts for eIPC.** Jobs that do not build or run eIPC code are not reported as eIPC validation (ADR-208).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| 11 workflow files are outside the allowlist; `ci.yml` has no workflow guard or approval gate | [.github/workflows/](../../.github/workflows/ci.yml) (15 files); `governance/workflows.json` in `embeddedos-org/.github` | [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101) |
| Two tag-triggered release paths create GitHub releases | `release` job in [ci.yml](../../.github/workflows/ci.yml); [release.yml](../../.github/workflows/release.yml); ADR-205 clause 8 | [eIPC#101](https://github.com/embeddedos-org/eIPC/issues/101) |
| `eipc-server` has no readiness or negative tests | No test file in `cmd/eipc-server/`; end-to-end flow stage 9 | EI09 ([eSec#21](https://github.com/embeddedos-org/eSec/issues/21)) |
| Scheduled EoSim workflows do not exercise eIPC but run under eIPC's name ("EoSim CLI Validation Results — EIPC") | [simulation-test.yml](../../.github/workflows/simulation-test.yml) `sanity-gate` job; ADR-208 | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
