# eIPC: dependency graph

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Build and runtime dependencies

| Dependency | Version | Where pinned | Used for |
| --- | --- | --- | --- |
| Go toolchain | 1.26.10 (minimum) | `go` line of [go.mod](../../go.mod); `go-version-file: go.mod` in [ci.yml](../../.github/workflows/ci.yml); `go-version: "1.26.10"` in [release.yml](../../.github/workflows/release.yml), [codeql.yml](../../.github/workflows/codeql.yml), [nightly.yml](../../.github/workflows/nightly.yml), [weekly.yml](../../.github/workflows/weekly.yml) | Library, binaries, tests |
| Go third-party modules | None | [go.mod](../../go.mod) has no `require` block; [go.sum](../../go.sum) is empty | The Go code uses the standard library only |
| CMake | 3.14 or newer | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) (`cmake_minimum_required`) | C SDK build |
| C compiler | Any C11 compiler | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) (`CMAKE_C_STANDARD 11`) | C SDK |
| SHA-256 for the C SDK | In-tree implementation | [sdk/c/src/eipc_sha256.c](../../sdk/c/src/eipc_sha256.c) | No external crypto library is linked |
| Winsock | System library on Windows | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) (`ws2_32` when `WIN32`) | C SDK sockets |
| GitHub Actions | Major-version tags (for example `actions/checkout@v4`, `actions/setup-go@v5`, `softprops/action-gh-release@v2`, `sigstore/cosign-installer@v3`, `ossf/scorecard-action@v2.6.0`); the linked-issue reusable workflow is pinned to commit `9c70a24` | Files under [.github/workflows/](../../.github/workflows/ci.yml) | CI, release, scanning |
| `cyclonedx-gomod` | Latest at run time (`@latest`) | [release.yml](../../.github/workflows/release.yml) | CycloneDX SBOM |
| `govulncheck` | Latest at run time (`@latest`) | [weekly.yml](../../.github/workflows/weekly.yml) | Known-vulnerability scan of Go dependencies |
| `fpm` | Distribution gem, unpinned | [release.yml](../../.github/workflows/release.yml) | deb and rpm packages |
| EoSim | 3.0.1, cloned from source | `EOSIM_VERSION` in [simulation-test.yml](../../.github/workflows/simulation-test.yml), [qemu-test.yml](../../.github/workflows/qemu-test.yml), [eosim-sanity.yml](../../.github/workflows/eosim-sanity.yml) | Scheduled EoSim platform smoke checks (they do not exercise eIPC code) |
| Dependency updates | Weekly Dependabot for `github-actions` and `gomod` | [.github/dependabot.yml](../../.github/dependabot.yml) | Update pull requests |

## Organisation repositories consumed and consuming

Consumed:

| Repository | What | Where |
| --- | --- | --- |
| `embeddedos-org/.github` | Reusable `linked-issue-policy.yml` at a pinned commit | [.github/workflows/linked-issue.yml](../../.github/workflows/linked-issue.yml) |
| EoSim | CLI installed at tag v3.0.1 in scheduled workflows | [simulation-test.yml](../../.github/workflows/simulation-test.yml) |

eIPC consumes no organisation repository at build or run time.

Consuming (observed in `origin/master` checkouts on 2026-12-15; paths are in those repositories, not in eIPC):

| Repository (commit) | How it consumes eIPC | Pin |
| --- | --- | --- |
| embeddedos-stack (bf799e0) | `manifests/eai-edge.yml` lists eIPC as the eai-edge transport | `rev: v0.1.0` |
| embeddedos-stack (bf799e0) | `superproject/eai-edge/CMakeLists.txt` fetches eIPC with CMake FetchContent | `EFAB_PIN_EIPC "v3.0.0"`; the disagreement with the manifest is OD-2 |
| embeddedos-stack (bf799e0) | `ecosystem.json` lists eIPC (`backend/eIPC`) | none |
| eNI (8d4eb23) | `CMakeLists.txt` option `ENI_EIPC_ENABLED` (default OFF) adds `../eipc/sdk/c` as a sibling source tree | none (sibling directory) |
| eAI (f90c374) | `CMakeLists.txt` option `EAI_EIPC_ENABLED` (default OFF) adds `../eipc/sdk/c`; its BCI module has its own eIPC-named socket code (`bci/include/eai_bci/eipc.h`, `bci/src/bci_eipc.c`) that does not include the C SDK headers; wire compatibility is not verified | none (sibling directory) |
| ebuild (d30ae52) | `layers/eipc/` holds a vendored copy of this repository | none; `architecture.md` §2 notes `layers/eipc` has no pin or drift guard |

## Dependency diagram

```mermaid
graph LR
    subgraph eipc["eIPC"]
        GO["Go module (stdlib only)"]
        C["C SDK (C11, in-tree SHA-256)"]
    end
    GOTC["Go 1.26.10"] --> GO
    CMAKE["CMake 3.14+"] --> C
    STACKM["embeddedos-stack manifest (v0.1.0)"] --> GO
    STACKS["embeddedos-stack superproject (v3.0.0)"] --> GO
    ENI["eNI (ENI_EIPC_ENABLED, OFF)"] --> C
    EAI["eAI (EAI_EIPC_ENABLED, OFF)"] --> C
    EBUILD["ebuild layers/eipc (vendored, no pin)"] -.-> GO
    ORGGH["embeddedos-org/.github linked-issue-policy (SHA pin)"] --> CI["eIPC CI"]
    EOSIM["EoSim v3.0.1"] --> CI
```

## Licence notes

- eIPC is MIT licensed ([LICENSE](../../LICENSE)); REUSE metadata declares MIT for all files ([.reuse/dep5](../../.reuse/dep5)); [NOTICE](../../NOTICE) exists.
- Source files carry `SPDX-License-Identifier: MIT` headers (for example [core/endpoint.go](../../core/endpoint.go), [protocol/frame.go](../../protocol/frame.go)).
- The Go module has no third-party dependencies, so no third-party licence obligations arise from `go.mod`. The C SDK links no third-party library.
- The release workflow generates CycloneDX and SPDX SBOMs ([release.yml](../../.github/workflows/release.yml)).

## Current state

- The Go module depends only on the standard library and the C SDK only on the C library and, on Windows, Winsock.
- Consumers pin eIPC inconsistently: v0.1.0 in the eai-edge manifest, v3.0.0 in the superproject, sibling source trees in eNI and eAI, and an unpinned copy in ebuild.
- The repository's own version strings disagree ([Makefile](../../Makefile) `0.2.0`, [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) `1.0.0`, [CITATION.cff](../../CITATION.cff) `3.0.0`); [README.md](../../README.md) states this.

## Target state (v10.2.1)

- **One composition authority.** embeddedos-stack pins eIPC; consumers take the pin from one source, and the eai-edge pin authority is decided under OD-2 (ADR-203; EI01).
- **Vendored copies under pin policy.** `layers/*` in ebuild, including `layers/eipc`, get provenance pins and the same drift guard (EB:B01).
- **Pinned tools.** Build, SBOM and signing tools are pinned in allowlisted workflow files so a release can be reproduced (ADR-205 clause 8; ADR-208).
- **One version identity.** Every version string in the repository derives from the release tag.

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| eai-edge pins eIPC at two different tags | embeddedos-stack `manifests/eai-edge.yml` `rev: v0.1.0` versus `superproject/eai-edge/CMakeLists.txt` `EFAB_PIN_EIPC "v3.0.0"` (bf799e0) | EI01 ([embeddedos-stack#66](https://github.com/embeddedos-org/embeddedos-stack/issues/66)), OD-2 |
| ebuild carries an unpinned vendored copy of eIPC | ebuild `layers/eipc/` (d30ae52); `architecture.md` §2 vendored-sources paragraph | EB:B01 ([ebuild#556](https://github.com/embeddedos-org/ebuild/issues/556)) |
| eNI and eAI consume the C SDK from a sibling directory with no version pin | eNI and eAI `CMakeLists.txt` `add_subdirectory(.../../eipc/sdk/c ...)` (8d4eb23, f90c374) | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Version identifiers disagree inside the repository | [Makefile](../../Makefile), [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt), [CITATION.cff](../../CITATION.cff), [SECURITY.md](../../SECURITY.md) | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
