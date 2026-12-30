# eIPC: dependency graph

- Status: Proposed
- Last verified against: master at ae9714e
- Organisation design: EoS v10.2.1 (`.github/docs/ecosystem/`)

## Internal package graph

Derived from the `import` blocks of every non-test Go file outside `examples/` at ae9714e (standard-library imports omitted).

| Package | Imports inside the module | Imported by |
| --- | --- | --- |
| `protocol` | none | `core`, `transport`, `transport/shm`, binaries |
| `transport` | `protocol` | `core`, `transport/tcp`, `transport/unix`, `transport/shm`, `transport/windows`, `cmd/eipc-server` |
| `transport/tcp` | `transport` | binaries, examples |
| `transport/unix`, `transport/windows` | `transport` | none in the repository |
| `transport/shm` | `protocol`, `transport` | none in the repository |
| `security/integrity`, `security/replay` | none | `core` |
| `security/encryption`, `security/keyring` | none | none in the repository |
| `core` | `protocol`, `security/integrity`, `security/replay`, `transport` | `security/auth`, `security/capability`, all `services/*` except `audit`, binaries |
| `security/auth`, `security/capability` | `core` | `cmd/eipc-server` |
| `services/audit` | none | `services/broker`, `services/policy`, `cmd/eipc-server` |
| `services/registry`, `services/health` | `core` | `services/broker` (registry), `cmd/eipc-server` |
| `services/broker` | `core`, `services/audit`, `services/registry` | none in the repository |
| `services/policy` | `core`, `services/audit` | none in the repository |
| `config` | none | binaries |
| `cmd/eipc-server` | `config`, `core`, `protocol`, `security/auth`, `security/capability`, `services/audit`, `services/health`, `services/registry`, `transport`, `transport/tcp` | none |
| `cmd/eipc-client`, `cmd/eipc-cli` | `config`, `core`, `protocol`, `transport/tcp` | none |

```mermaid
graph TD
    PROTO["protocol"]
    TR["transport"] --> PROTO
    TCP["transport/tcp"] --> TR
    UNIX["transport/unix"] --> TR
    SHM["transport/shm"] --> TR
    WIN["transport/windows"] --> TR
    CORE["core"] --> PROTO
    CORE --> TR
    CORE --> INT["security/integrity"]
    CORE --> RPL["security/replay"]
    AUTH["security/auth"] --> CORE
    CAP["security/capability"] --> CORE
    REG["services/registry"] --> CORE
    HLT["services/health"] --> CORE
    BRK["services/broker"] --> REG
    BRK --> AUD["services/audit"]
    POL["services/policy"] --> AUD
    SRV["cmd/eipc-server"] --> AUTH
    SRV --> CAP
    SRV --> HLT
    SRV --> REG
    SRV --> AUD
    SRV --> TCP
    SRV --> CFG["config"]
    CLIB["cmd/eipc-client, eipc-cli"] --> CORE
    CLIB --> TCP
    CLIB --> CFG
```

## Build and runtime dependencies

| Dependency | Version | Where pinned | Used for |
| --- | --- | --- | --- |
| Go toolchain | 1.26.10 (minimum) | `go` line of [go.mod](../../go.mod); `go-version-file: go.mod` in [ci.yml](../../.github/workflows/ci.yml); `go-version: "1.26.10"` in [release.yml](../../.github/workflows/release.yml), [codeql.yml](../../.github/workflows/codeql.yml), [nightly.yml](../../.github/workflows/nightly.yml), [weekly.yml](../../.github/workflows/weekly.yml) | Library, binaries, tests |
| Go third-party modules | None | [go.mod](../../go.mod) has no `require` block; [go.sum](../../go.sum) is empty | The Go code uses the standard library only |
| CMake | 3.14 or newer (3.10 for the test subdirectory) | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt), [sdk/c/tests/CMakeLists.txt](../../sdk/c/tests/CMakeLists.txt) (`cmake_minimum_required`) | C SDK build |
| C compiler | Any C11 compiler | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) (`CMAKE_C_STANDARD 11`, required) | C SDK |
| SHA-256 for the C SDK | In-tree implementation | [sdk/c/src/eipc_sha256.c](../../sdk/c/src/eipc_sha256.c) | No external crypto library is linked |
| Winsock | System library on Windows | [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) (`ws2_32` when `WIN32`) | C SDK sockets |
| CI runners | `ubuntu-22.04`, `windows-2022`, `macos-latest` (ci.yml); `ubuntu-latest`, `windows-latest`, `macos-latest` elsewhere | `runs-on` and matrices in [.github/workflows/](../../.github/workflows/ci.yml) | All jobs |
| GitHub Actions (first party) | `actions/checkout@v4`, `actions/setup-go@v5`, `actions/setup-python@v5`, `actions/upload-artifact@v4`, `actions/download-artifact@v4`, `actions/github-script@v7`, `actions/configure-pages@v4`, `actions/upload-pages-artifact@v3`, `actions/deploy-pages@v4`, `github/codeql-action/*@v3` | Major-version tags in [.github/workflows/](../../.github/workflows/ci.yml) | CI, release, scanning, pages |
| GitHub Actions (third party) | `softprops/action-gh-release@v2`, `sigstore/cosign-installer@v3`, `anchore/sbom-action@v0`, `ossf/scorecard-action@v2.6.0` | Major-version or release tags in [release.yml](../../.github/workflows/release.yml), [ci.yml](../../.github/workflows/ci.yml), [book-build.yml](../../.github/workflows/book-build.yml), [scorecard.yml](../../.github/workflows/scorecard.yml) | Releases, signing, SBOM, Scorecard |
| Organisation reusable workflow | `linked-issue-policy.yml` at commit `9c70a2440f2cfca5551523fc0a18d7e77bf31ab3` | [linked-issue.yml](../../.github/workflows/linked-issue.yml) | Linked-issue policy |
| `cyclonedx-gomod` | Latest at run time (`@latest`) | [release.yml](../../.github/workflows/release.yml) | CycloneDX SBOM |
| `govulncheck` | Latest at run time (`@latest`) | [weekly.yml](../../.github/workflows/weekly.yml) | Known-vulnerability scan of Go dependencies |
| `fpm` | Distribution gem, unpinned | [release.yml](../../.github/workflows/release.yml) `package-debrpm` | deb and rpm packages |
| pandoc, Eisvogel | `PANDOC_VERSION: "3.6.1"`, `EISVOGEL_VERSION: "3.4.0"` | [book-build.yml](../../.github/workflows/book-build.yml) | Book PDF |
| manim, edge-tts, mutagen | `manim==0.18.1`; the others unpinned | [video-build.yml](../../.github/workflows/video-build.yml); [promo/generate_audio.py](../../promo/generate_audio.py) imports | Promo video |
| Python | 3.10, 3.11, 3.12 | `python-version` in the EoSim workflows | EoSim checks |
| EoSim | 3.0.1, cloned from source at tag `v3.0.1` | `EOSIM_VERSION` in [simulation-test.yml](../../.github/workflows/simulation-test.yml), [qemu-test.yml](../../.github/workflows/qemu-test.yml), [eosim-sanity.yml](../../.github/workflows/eosim-sanity.yml) | Scheduled EoSim platform smoke checks (they do not exercise eIPC code) |
| Container base | `ubuntu:22.04` with distribution packages (CMake, Ninja, cross compilers, QEMU) | [Dockerfile](../../Dockerfile) | Unused container recipe |
| Dependency updates | Weekly Dependabot for `github-actions` and `gomod` | [.github/dependabot.yml](../../.github/dependabot.yml) | Update pull requests |

### Vendored and in-tree third-party code

There is no vendored third-party directory (`git ls-files` shows no `vendor/`, `third_party/` or `external/` path, and [go.sum](../../go.sum) is empty). The C SDK's SHA-256 ([sdk/c/src/eipc_sha256.c](../../sdk/c/src/eipc_sha256.c)) and JSON code ([sdk/c/src/eipc_json.c](../../sdk/c/src/eipc_json.c)) carry the project's own MIT header. The reverse case exists: ebuild carries a vendored copy of eIPC in `layers/eipc/` (below).

## Organisation repositories consumed and consuming

Consumed:

| Repository | What | Where |
| --- | --- | --- |
| `embeddedos-org/.github` | Reusable `linked-issue-policy.yml` at a pinned commit | [.github/workflows/linked-issue.yml](../../.github/workflows/linked-issue.yml) |
| EoSim | CLI installed at tag v3.0.1 in scheduled workflows | [simulation-test.yml](../../.github/workflows/simulation-test.yml), [qemu-test.yml](../../.github/workflows/qemu-test.yml), [eosim-sanity.yml](../../.github/workflows/eosim-sanity.yml) |
| eAI (by value, not by build) | `TensorDtype` numeric values mirror eAI `eai_dtype_t` (comment in [protocol/tensor.go](../../protocol/tensor.go)) | No build or test link; drift is not checked |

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
    EAIDT["eAI eai_dtype_t values"] -. "mirrored by hand" .-> GO
    EBUILD["ebuild layers/eipc (vendored, no pin)"] -.-> GO
    ORGGH["embeddedos-org/.github linked-issue-policy (SHA pin)"] --> CI["eIPC CI"]
    EOSIM["EoSim v3.0.1"] --> CI
    LATEST["cyclonedx-gomod, govulncheck (@latest)"] --> CI
```

## Licence notes

- eIPC is MIT licensed ([LICENSE](../../LICENSE)); REUSE metadata declares MIT for all files ([.reuse/dep5](../../.reuse/dep5)); [NOTICE](../../NOTICE) exists.
- Source files carry `SPDX-License-Identifier: MIT` headers (for example [core/endpoint.go](../../core/endpoint.go), [protocol/frame.go](../../protocol/frame.go), [sdk/c/src/eipc_sha256.c](../../sdk/c/src/eipc_sha256.c)).
- The Go module has no third-party dependencies, so no third-party licence obligations arise from `go.mod`. The C SDK links no third-party library.
- Build-time tools (pandoc, Eisvogel, manim, edge-tts, fpm, cosign, CycloneDX, Syft through `anchore/sbom-action`) are not redistributed in eIPC artefacts; their licences were not reviewed for this set.
- The release workflow generates CycloneDX and SPDX SBOMs ([release.yml](../../.github/workflows/release.yml)).

## Current state

- The Go module depends only on the standard library and the C SDK only on the C library and, on Windows, Winsock.
- Inside the module, `protocol` is the leaf; `core` sits above `protocol`, `transport` and two `security` packages; services and binaries sit on top. Four packages (`services/broker`, `services/policy`, `security/encryption`, `security/keyring`) and three transports (`unix`, `shm`, `windows`) have no importer in the repository.
- Consumers pin eIPC inconsistently: v0.1.0 in the eai-edge manifest, v3.0.0 in the superproject, sibling source trees in eNI and eAI, and an unpinned copy in ebuild.
- The repository's own version strings disagree ([Makefile](../../Makefile) `0.2.0`, [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt) `1.0.0`, [CITATION.cff](../../CITATION.cff) `3.0.0`, [Doxyfile](../../Doxyfile) `0.1.0`); [README.md](../../README.md) states this. The Makefile and `release.yml` pass `-X main.version=…`, but no `cmd/` package declares `version`, so the built binaries do not carry the value.
- Two release-time tools are fetched at `@latest` ([release.yml](../../.github/workflows/release.yml), [weekly.yml](../../.github/workflows/weekly.yml)); the design asks for pinned tools (target state below).

## Target state (v10.2.1)

- **One composition authority.** embeddedos-stack pins eIPC; consumers take the pin from one source, and the eai-edge pin authority is decided under OD-2 (ADR-203; EI01).
- **Vendored copies under pin policy.** `layers/*` in ebuild, including `layers/eipc`, get provenance pins and the same drift guard (EB:B01).
- **Pinned tools.** Build, SBOM and signing tools are pinned in allowlisted workflow files so a release can be reproduced (ADR-205 clause 8; ADR-208).
- **One version identity.** Every version string in the repository derives from the release tag, and the release fails when they differ (EI27, EI35).
- **Shared value tables checked.** Values mirrored from another repository (the eAI dtype table) come from one contract with shared vectors (ADR-203 clause 3).

## Gaps

| Gap | Evidence | Tracked by |
| --- | --- | --- |
| eai-edge pins eIPC at two different tags | embeddedos-stack `manifests/eai-edge.yml` `rev: v0.1.0` versus `superproject/eai-edge/CMakeLists.txt` `EFAB_PIN_EIPC "v3.0.0"` (bf799e0) | EI01 ([embeddedos-stack#66](https://github.com/embeddedos-org/embeddedos-stack/issues/66)), OD-2 |
| ebuild carries an unpinned vendored copy of eIPC | ebuild `layers/eipc/` (d30ae52); `architecture.md` §2 vendored-sources paragraph | EB:B01 ([ebuild#556](https://github.com/embeddedos-org/ebuild/issues/556)) |
| eNI and eAI consume the C SDK from a sibling directory with no version pin | eNI and eAI `CMakeLists.txt` `add_subdirectory(.../../eipc/sdk/c ...)` (8d4eb23, f90c374) | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) |
| Version identifiers disagree inside the repository, and `-X main.version` targets a symbol that does not exist | [Makefile](../../Makefile), [sdk/c/CMakeLists.txt](../../sdk/c/CMakeLists.txt), [CITATION.cff](../../CITATION.cff), [Doxyfile](../../Doxyfile), [SECURITY.md](../../SECURITY.md); [release.yml](../../.github/workflows/release.yml) `-ldflags` | [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104), EI35 ([eOffice#142](https://github.com/embeddedos-org/eOffice/issues/142)) |
| The tensor dtype table is copied from eAI by value with no shared contract or check | [protocol/tensor.go](../../protocol/tensor.go) comment "Numeric values mirror eAI's eai_dtype_t" | tracked in [eIPC#104](https://github.com/embeddedos-org/eIPC/issues/104) (part of the tensor-descriptor contract gap in [DATA-FLOW.md](DATA-FLOW.md#gaps)) |
