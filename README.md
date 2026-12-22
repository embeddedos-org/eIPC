# eIPC — Secure Inter-Process Communication

[![CI](https://github.com/embeddedos-org/eIPC/actions/workflows/ci.yml/badge.svg)](https://github.com/embeddedos-org/eIPC/actions/workflows/ci.yml)
[![CodeQL](https://github.com/embeddedos-org/eIPC/actions/workflows/codeql.yml/badge.svg)](https://github.com/embeddedos-org/eIPC/actions/workflows/codeql.yml)
[![Scorecard](https://github.com/embeddedos-org/eIPC/actions/workflows/scorecard.yml/badge.svg)](https://github.com/embeddedos-org/eIPC/actions/workflows/scorecard.yml)
[![Release](https://github.com/embeddedos-org/eIPC/actions/workflows/release.yml/badge.svg)](https://github.com/embeddedos-org/eIPC/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

eIPC is an authenticated, transport-agnostic inter-process communication
library written in Go (module `github.com/embeddedos-org/eipc`), with a C SDK
for C/embedded-adjacent clients. It exchanges framed message envelopes over
pluggable transports, signs frames with HMAC-SHA256, and checks
per-operation capabilities on the server side.

## Status

**Experimental.** The Go library, server/client binaries and C SDK have
unit, fuzz, integration and stress tests, but the security model is
still being hardened and the APIs may change. Do not rely on it as the only
security boundary in production systems yet.

Version strings are not yet unified: the `Makefile` stamps binaries with
`0.2.0`, the C SDK CMake package reports `1.0.0`, `CITATION.cff` says
`3.0.0`, and `CHANGELOG.md` also lists org-wide `3.0.x` release entries.

## What it does

- **Pluggable transports** (`transport/`) — TCP with optional TLS/mTLS and
  Unix domain sockets. Two more are partial: `transport/shm` is an
  in-process ring buffer (goroutine to goroutine, not yet cross-process
  shared memory), and `transport/windows` is a named-pipe-style API that
  currently runs over plain TCP (`host:port`) rather than Windows named pipes.
- **Framed binary protocol** — length-prefixed frames with a header/payload
  codec (`protocol/`), with fuzz tests for the decoder.
- **Frame integrity and replay protection** — HMAC-SHA256 frame signing
  (`security/integrity`) and sequence-based replay tracking
  (`security/replay`).
- **Authentication and authorization** — challenge/response peer
  authentication with session TTL (`security/auth`), capability tokens mapped
  to allowed operations (`security/capability`), AES encryption helpers
  (`security/encryption`) and a keyring (`security/keyring`).
- **Services** — broker, registry, health, policy and audit
  (`services/`).
- **Zero-copy tensor descriptors** — `protocol.TensorDescriptor` names a
  tensor span inside a shared-memory segment so only the descriptor crosses
  the IPC boundary; `protocol.TensorRegistry` rejects overlapping live spans,
  and `core/tensor_message.go` binds a descriptor to a message capability.
  The descriptor format and checks are implemented; mapping a segment
  across processes depends on the shm transport, which is in-process today.
  See `docs/track1/`.
- **Binaries** — `eipc-server`, `eipc-client`, and the `eipc-cli`
  debugging tool (`cmd/`). The reference server ships an example
  service/capability table for NIA, AIL and eBot clients.
- **C SDK** — static libraries `eipc_c` and `eipc_easy` (CMake targets
  `eipc::eipc`, `eipc::easy`) with client, server, transport, frame, HMAC and
  JSON code under `sdk/c/`.

## Where it fits in EoS

eIPC is the IPC layer in the EoS services tier: same-host transports plus the
registry, broker, policy and audit services that other host services use to
talk to each other. Per the EoS design, the C binding is intended for
MCU-adjacent and gateway-critical paths, while the Go services are host-side
and off the critical path.

## Requirements

- Go 1.26.10 or newer (set by the `go` line in `go.mod`)
- For the C SDK: CMake 3.14+ and a C11 compiler

## Quick start

### Build

```bash
make build          # bin/eipc-server and bin/eipc-client
make build-cli      # bin/eipc-cli
make build-all      # cross-compile: linux amd64/arm64/armv7, darwin amd64/arm64, windows amd64/arm64
```

### Run the example

The `hello-eipc` example uses a built-in demo key. From two terminals (see
[`examples/hello-eipc/README.md`](examples/hello-eipc/README.md)):

```bash
# Terminal 1 — server
cd examples/hello-eipc && go run ./server/

# Terminal 2 — client
cd examples/hello-eipc && go run ./client/
```

### Run the server and CLI

`eipc-server` and `eipc-cli` refuse to start without a shared HMAC key of at
least 32 bytes, provided via `EIPC_HMAC_KEY` or `EIPC_KEY_FILE`:

```bash
export EIPC_HMAC_KEY='<at least 32 bytes of secret>'
./bin/eipc-server                 # listens on EIPC_LISTEN_ADDR or the default address

./bin/eipc-cli send   --addr 127.0.0.1:9090 --type chat --payload '{"text":"hello"}'
./bin/eipc-cli listen --addr 127.0.0.1:9090
./bin/eipc-cli ping   --addr 127.0.0.1:9090
```

Other environment variables read by `config/` and `transport/tcp`:
`EIPC_HMAC_KEY_<SERVICE>` / `EIPC_KEY_FILE_<SERVICE>` (per-service keys),
`EIPC_SESSION_TTL`, `EIPC_MAX_CONNECTIONS`, `EIPC_TLS_CERT`, `EIPC_TLS_KEY`,
`EIPC_TLS_CA`, and `EIPC_TLS_AUTO_CERT`.

## Test

Go:

```bash
make test           # go test -race -v ./...
make bench          # go test -bench=. -benchmem ./core/ ./protocol/
make vet            # go vet ./...
```

C SDK (same steps as the `c-tests` CI job; keep the Debug build type, the
tests are `assert()`-based):

```bash
cmake -S sdk/c -B build -DCMAKE_BUILD_TYPE=Debug -DBUILD_TESTING=ON
cmake --build build
ctest --test-dir build --output-on-failure
```

C SDK micro-benchmarks (opt-in, off by default and not part of ctest; build
Release so the numbers describe optimised code):

```bash
cmake -S sdk/c -B build-bench -DCMAKE_BUILD_TYPE=Release -DEIPC_BUILD_BENCH=ON
cmake --build build-bench --target bench_eipc
./build-bench/bench/bench_eipc -count 10        # -benchtime MS, -filter TEXT
```

It times `eipc_hmac_sign` (64 B, 1 KB, 5 KB), `eipc_frame_encode`/`decode`,
`eipc_chat_request_to_json`, and `eipc_transport_send_frame`/`recv_frame` over
a loopback TCP connection, and prints one Go-benchmark-format line per
repetition (usable with `benchstat`) followed by the median and minimum ns/op.

The Python files under `tests/unit`, `tests/functional`, `tests/performance`
and `tests/simulation` (run by `run_all_tests.py`) are self-contained and do
not exercise the Go or C code; the Go `*_test.go` files and the C SDK tests
are the real test suites.

## Repository layout

| Path | Contents |
|------|----------|
| `core/` | `Endpoint` API, message envelope, router, lifecycle, tensor message binding |
| `protocol/` | Frame/header definitions, codec, tensor descriptors and registry |
| `transport/` | `tcp`, `unix`, `shm` (in-process), `windows` (TCP fallback) transports |
| `security/` | `auth`, `capability`, `encryption`, `integrity`, `keyring`, `replay` |
| `services/` | `broker`, `registry`, `health`, `policy`, `audit` |
| `config/` | Environment-based configuration (keys, listen address, TLS, limits) |
| `cmd/` | `eipc-server`, `eipc-client`, `eipc-cli` |
| `sdk/c/` | C SDK (CMake) with its own tests |
| `examples/` | `hello-eipc` minimal client/server |
| `tests/` | Go integration, security and stress tests (plus the Python scripts noted above) |
| `docs/` | Architecture, API reference, security model, design notes |

## Documentation

- [Architecture](docs/architecture.md)
- [API reference](docs/api-reference.md)
- [Security model](docs/security-model.md)
- [Key management](docs/key-management.md)
- [Use cases](docs/use-cases.md)
- [Performance](docs/performance.md) and [benchmarks](docs/benchmarks.md)
- Zero-copy tensor transport: [design sketch](docs/track1/zero-copy-tensor-ipc.md),
  [descriptor implementation](docs/track1/tensor-transport.md)
- [Wiki pages](docs/wiki/Home.md)
- [Changelog](CHANGELOG.md)

`mkdocs.yml` configures a MkDocs site for `docs/` with
`site_url: https://embeddedos-org.github.io/eIPC/`. The current
`deploy-pages.yml` workflow publishes the static product page in `docs/site/`
to GitHub Pages; there is no workflow that builds the MkDocs site.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and the
[Code of Conduct](CODE_OF_CONDUCT.md). Report security issues as described in
[SECURITY.md](SECURITY.md), not in public issues.

## License

MIT — see [LICENSE](LICENSE). Copyright (c) 2024-2026 EmbeddedOS (EoS)
Research Foundation.

Part of [embeddedos-org](https://github.com/embeddedos-org).
