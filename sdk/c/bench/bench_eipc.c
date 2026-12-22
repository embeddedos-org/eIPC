// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

/*
 * EIPC C SDK micro-benchmarks.
 *
 * Built only when the C SDK is configured with -DEIPC_BUILD_BENCH=ON; it is
 * not a test and is not registered with ctest. Build it Release (-O2) so the
 * numbers describe optimised code:
 *
 *   cmake -S sdk/c -B build-bench -DCMAKE_BUILD_TYPE=Release -DEIPC_BUILD_BENCH=ON
 *   cmake --build build-bench --target bench_eipc
 *   ./build-bench/bench/bench_eipc [-count N] [-benchtime MS] [-filter TEXT]
 *
 *   -count N       repetitions per benchmark (default 10)
 *   -benchtime MS  target wall time of one repetition in ms (default 100)
 *   -filter TEXT   run only benchmarks whose name contains TEXT
 *
 * Each repetition prints one line in Go benchmark format
 * ("BenchmarkName <iterations> <ns> ns/op"), so the output can also be fed
 * to benchstat. A summary with the median and minimum ns/op over the
 * repetitions is printed at the end.
 *
 * Timing uses a monotonic clock: QueryPerformanceCounter on Windows,
 * clock_gettime(CLOCK_MONOTONIC) elsewhere.
 *
 * The Transport* benchmarks run over a TCP connection on 127.0.0.1 made
 * with the SDK's own eipc_transport_listen/connect/accept, with the SDK's
 * default socket options (Nagle left on), both ends in this one thread.
 * TransportSend times eipc_transport_send_frame alone (the peer drains the
 * bytes outside the timed region), TransportRecv times
 * eipc_transport_recv_frame alone (the frames are queued outside the timed
 * region), and TransportRoundTrip times one send_frame plus the matching
 * recv_frame.
 */

#if !defined(_WIN32) && !defined(_POSIX_C_SOURCE)
#define _POSIX_C_SOURCE 200809L
#endif

#include "eipc.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#ifdef _WIN32
  #include <winsock2.h>
  #include <ws2tcpip.h>
  #include <windows.h>
  typedef int bench_socklen_t;
#else
  #include <time.h>
  #include <sys/socket.h>
  #include <netinet/in.h>
  #include <arpa/inet.h>
  typedef socklen_t bench_socklen_t;
#endif

#define MAX_REPS        100
#define TRANSPORT_BATCH 4

/* Results are folded into this so the compiler cannot drop the work. */
static volatile uint32_t g_sink;

/* ── Monotonic clock ───────────────────────────────────────────────── */

static uint64_t now_ns(void) {
#ifdef _WIN32
    static LARGE_INTEGER freq;
    LARGE_INTEGER t;
    if (freq.QuadPart == 0)
        QueryPerformanceFrequency(&freq);
    QueryPerformanceCounter(&t);
    return (uint64_t)((double)t.QuadPart * 1e9 / (double)freq.QuadPart);
#else
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (uint64_t)ts.tv_sec * 1000000000ULL + (uint64_t)ts.tv_nsec;
#endif
}

static void die(const char *what) {
    fprintf(stderr, "bench_eipc: %s\n", what);
    exit(2);
}

/* ── Fixtures ──────────────────────────────────────────────────────── */

static const uint8_t g_key[] = "bench-hmac-key-0123456789abcdef";
static uint8_t g_data[5120];

/* A signed frame the way eipc_client/eipc_server build one: a JSON
 * header, a payload of payload_len bytes and the HMAC flag with a MAC. */
static void make_frame(eipc_frame_t *frame, uint32_t payload_len) {
    eipc_header_t hdr;
    char header_json[EIPC_MAX_HEADER];
    size_t written = 0;
    uint8_t signable[EIPC_FRAME_BUF_SIZE];
    size_t signable_len;
    uint32_t i;

    memset(&hdr, 0, sizeof(hdr));
    strncpy(hdr.service_id, "bench-client", sizeof(hdr.service_id) - 1);
    strncpy(hdr.session_id, "sess-0001", sizeof(hdr.session_id) - 1);
    strncpy(hdr.request_id, "req-00000001", sizeof(hdr.request_id) - 1);
    strncpy(hdr.capability, "tool_exec", sizeof(hdr.capability) - 1);
    hdr.sequence = 1;
    hdr.priority = EIPC_PRIORITY_P1;
    if (eipc_header_to_json(&hdr, header_json, sizeof(header_json),
                            &written) != EIPC_OK)
        die("eipc_header_to_json failed");

    memset(frame, 0, sizeof(*frame));
    frame->version = EIPC_PROTOCOL_VER;
    frame->msg_type = EIPC_MSG_INTENT;
    frame->flags = EIPC_FLAG_HMAC;
    memcpy(frame->header, header_json, written);
    frame->header_len = (uint32_t)written;
    for (i = 0; i < payload_len; i++)
        frame->payload[i] = (uint8_t)('a' + i % 26);
    frame->payload_len = payload_len;

    signable_len = eipc_frame_signable_bytes(frame, signable, sizeof(signable));
    if (signable_len == 0)
        die("eipc_frame_signable_bytes failed");
    eipc_hmac_sign(g_key, sizeof(g_key) - 1, signable, signable_len, frame->mac);
}

/* ── Benchmarks: each runs n operations and returns the timed ns ───── */

static uint64_t run_hmac(uint64_t n, size_t len) {
    uint8_t mac[EIPC_MAC_SIZE];
    uint64_t i, t0 = now_ns();
    for (i = 0; i < n; i++) {
        eipc_hmac_sign(g_key, sizeof(g_key) - 1, g_data, len, mac);
        g_sink += mac[0];
    }
    return now_ns() - t0;
}

static uint64_t bench_hmac_64(uint64_t n)  { return run_hmac(n, 64); }
static uint64_t bench_hmac_1k(uint64_t n)  { return run_hmac(n, 1024); }
static uint64_t bench_hmac_5k(uint64_t n)  { return run_hmac(n, 5120); }

static uint64_t run_encode(uint64_t n, uint32_t payload_len) {
    static eipc_frame_t frame;
    uint8_t buf[EIPC_FRAME_BUF_SIZE];
    size_t out_len = 0;
    uint64_t i, t0;

    make_frame(&frame, payload_len);
    t0 = now_ns();
    for (i = 0; i < n; i++) {
        if (eipc_frame_encode(&frame, buf, sizeof(buf), &out_len) != EIPC_OK)
            die("eipc_frame_encode failed");
        g_sink += buf[out_len - 1];
    }
    return now_ns() - t0;
}

static uint64_t bench_encode_1k(uint64_t n) { return run_encode(n, 1024); }
static uint64_t bench_encode_4k(uint64_t n) { return run_encode(n, EIPC_MAX_PAYLOAD); }

static uint64_t run_decode(uint64_t n, uint32_t payload_len) {
    static eipc_frame_t frame, out;
    uint8_t buf[EIPC_FRAME_BUF_SIZE];
    size_t len = 0;
    uint64_t i, t0;

    make_frame(&frame, payload_len);
    if (eipc_frame_encode(&frame, buf, sizeof(buf), &len) != EIPC_OK)
        die("eipc_frame_encode failed");
    t0 = now_ns();
    for (i = 0; i < n; i++) {
        if (eipc_frame_decode(buf, len, &out) != EIPC_OK)
            die("eipc_frame_decode failed");
        g_sink += out.mac[0];
    }
    return now_ns() - t0;
}

static uint64_t bench_decode_1k(uint64_t n) { return run_decode(n, 1024); }
static uint64_t bench_decode_4k(uint64_t n) { return run_decode(n, EIPC_MAX_PAYLOAD); }

static uint64_t bench_chat_json(uint64_t n) {
    static eipc_chat_request_t req;
    static char buf[EIPC_MAX_PAYLOAD * 2];
    size_t written = 0;
    uint64_t i, t0;
    size_t j;
    const char *line = "Summarise the \"sensor\" log below.\n";
    size_t line_len = strlen(line);

    memset(&req, 0, sizeof(req));
    strncpy(req.session_id, "sess-0001", sizeof(req.session_id) - 1);
    strncpy(req.model, "eai-small", sizeof(req.model) - 1);
    req.max_tokens = 256;
    for (j = 0; j + line_len < 512; j += line_len)
        memcpy(req.user_prompt + j, line, line_len);

    t0 = now_ns();
    for (i = 0; i < n; i++) {
        if (eipc_chat_request_to_json(&req, buf, sizeof(buf), &written) != EIPC_OK)
            die("eipc_chat_request_to_json failed");
        g_sink += (uint32_t)written;
    }
    return now_ns() - t0;
}

/* ── Transport (TCP on 127.0.0.1) ───────────────────────────────────── */

static eipc_socket_t g_tx = EIPC_INVALID_SOCKET;
static eipc_socket_t g_rx = EIPC_INVALID_SOCKET;

static void transport_open(void) {
    eipc_socket_t ls;
    struct sockaddr_in addr;
    bench_socklen_t addr_len = (bench_socklen_t)sizeof(addr);
    char address[64];
    int bufsize = 1 << 18;

    if (g_tx != EIPC_INVALID_SOCKET)
        return;
    if (eipc_transport_listen(&ls, "127.0.0.1:0") != EIPC_OK)
        die("eipc_transport_listen failed");
    memset(&addr, 0, sizeof(addr));
    if (getsockname(ls, (struct sockaddr *)&addr, &addr_len) != 0)
        die("getsockname failed");
    snprintf(address, sizeof(address), "127.0.0.1:%u",
             (unsigned)ntohs(addr.sin_port));
    if (eipc_transport_connect(&g_tx, address) != EIPC_OK)
        die("eipc_transport_connect failed");
    if (eipc_transport_accept(ls, &g_rx, NULL, 0) != EIPC_OK)
        die("eipc_transport_accept failed");
    eipc_transport_close(ls);

    /* Room for a whole batch in flight with nobody reading yet. */
    setsockopt(g_tx, SOL_SOCKET, SO_SNDBUF, (const char *)&bufsize, sizeof(bufsize));
    setsockopt(g_rx, SOL_SOCKET, SO_RCVBUF, (const char *)&bufsize, sizeof(bufsize));
}

static void raw_send(eipc_socket_t s, const uint8_t *p, size_t len) {
    while (len > 0) {
        int k = send(s, (const char *)p, (int)len, 0);
        if (k <= 0)
            die("send failed");
        p += k;
        len -= (size_t)k;
    }
}

static void raw_recv(eipc_socket_t s, uint8_t *p, size_t len) {
    while (len > 0) {
        int k = recv(s, (char *)p, (int)len, 0);
        if (k <= 0)
            die("recv failed");
        p += k;
        len -= (size_t)k;
    }
}

/* The exact bytes eipc_transport_send_frame puts on the wire. */
static size_t wire_bytes(const eipc_frame_t *frame, uint8_t *out) {
    size_t len = 0;
    if (eipc_frame_encode(frame, out + 4, EIPC_FRAME_BUF_SIZE, &len) != EIPC_OK)
        die("eipc_frame_encode failed");
    out[0] = (uint8_t)(len >> 24);
    out[1] = (uint8_t)(len >> 16);
    out[2] = (uint8_t)(len >> 8);
    out[3] = (uint8_t)len;
    return len + 4;
}

static uint64_t run_send(uint64_t n, uint32_t payload_len) {
    static eipc_frame_t frame;
    static uint8_t sink[TRANSPORT_BATCH * (EIPC_FRAME_BUF_SIZE + 4)];
    static uint8_t wire[EIPC_FRAME_BUF_SIZE + 4];
    size_t wire_len;
    uint64_t done = 0, total = 0, t0;
    int k;

    transport_open();
    make_frame(&frame, payload_len);
    wire_len = wire_bytes(&frame, wire);
    while (done < n) {
        int batch = (n - done) < TRANSPORT_BATCH ? (int)(n - done) : TRANSPORT_BATCH;
        t0 = now_ns();
        for (k = 0; k < batch; k++) {
            if (eipc_transport_send_frame(g_tx, &frame) != EIPC_OK)
                die("eipc_transport_send_frame failed");
        }
        total += now_ns() - t0;
        raw_recv(g_rx, sink, wire_len * (size_t)batch);
        g_sink += sink[0];
        done += (uint64_t)batch;
    }
    return total;
}

static uint64_t run_recv(uint64_t n, uint32_t payload_len) {
    static eipc_frame_t frame, out;
    static uint8_t wire[TRANSPORT_BATCH * (EIPC_FRAME_BUF_SIZE + 4)];
    size_t wire_len;
    uint64_t done = 0, total = 0, t0;
    int k;

    transport_open();
    make_frame(&frame, payload_len);
    wire_len = wire_bytes(&frame, wire);
    for (k = 1; k < TRANSPORT_BATCH; k++)
        memcpy(wire + (size_t)k * wire_len, wire, wire_len);
    while (done < n) {
        int batch = (n - done) < TRANSPORT_BATCH ? (int)(n - done) : TRANSPORT_BATCH;
        raw_send(g_tx, wire, wire_len * (size_t)batch);
        t0 = now_ns();
        for (k = 0; k < batch; k++) {
            if (eipc_transport_recv_frame(g_rx, &out) != EIPC_OK)
                die("eipc_transport_recv_frame failed");
        }
        total += now_ns() - t0;
        g_sink += out.mac[0];
        done += (uint64_t)batch;
    }
    return total;
}

static uint64_t run_roundtrip(uint64_t n, uint32_t payload_len) {
    static eipc_frame_t frame, out;
    uint64_t i, t0;

    transport_open();
    make_frame(&frame, payload_len);
    t0 = now_ns();
    for (i = 0; i < n; i++) {
        if (eipc_transport_send_frame(g_tx, &frame) != EIPC_OK)
            die("eipc_transport_send_frame failed");
        if (eipc_transport_recv_frame(g_rx, &out) != EIPC_OK)
            die("eipc_transport_recv_frame failed");
        g_sink += out.mac[0];
    }
    return now_ns() - t0;
}

static uint64_t bench_send_1k(uint64_t n)      { return run_send(n, 1024); }
static uint64_t bench_recv_1k(uint64_t n)      { return run_recv(n, 1024); }
static uint64_t bench_roundtrip_1k(uint64_t n) { return run_roundtrip(n, 1024); }
static uint64_t bench_roundtrip_4k(uint64_t n) { return run_roundtrip(n, EIPC_MAX_PAYLOAD); }

/* ── Driver ────────────────────────────────────────────────────────── */

typedef struct {
    const char *name;
    uint64_t (*fn)(uint64_t n);
} bench_t;

static const bench_t g_benches[] = {
    { "HMACSign/64B",            bench_hmac_64 },
    { "HMACSign/1KB",            bench_hmac_1k },
    { "HMACSign/5KB",            bench_hmac_5k },
    { "FrameEncode/1KB",         bench_encode_1k },
    { "FrameEncode/4KB",         bench_encode_4k },
    { "FrameDecode/1KB",         bench_decode_1k },
    { "FrameDecode/4KB",         bench_decode_4k },
    { "ChatRequestToJSON",       bench_chat_json },
    { "TransportSend/1KB",       bench_send_1k },
    { "TransportRecv/1KB",       bench_recv_1k },
    { "TransportRoundTrip/1KB",  bench_roundtrip_1k },
    { "TransportRoundTrip/4KB",  bench_roundtrip_4k },
};

#define NUM_BENCHES (sizeof(g_benches) / sizeof(g_benches[0]))

static int cmp_double(const void *a, const void *b) {
    double x = *(const double *)a, y = *(const double *)b;
    return (x > y) - (x < y);
}

/* Grow n until one run takes at least target_ns, then scale to it. */
static uint64_t calibrate(const bench_t *b, uint64_t target_ns) {
    uint64_t n = 1, t;
    for (;;) {
        t = b->fn(n);
        if (t >= target_ns / 10 || n >= (1ULL << 40))
            break;
        n *= 4;
    }
    if (t == 0)
        t = 1;
    n = (uint64_t)((double)n * (double)target_ns / (double)t);
    return n > 0 ? n : 1;
}

int main(int argc, char **argv) {
    int count = 10;
    uint64_t benchtime_ms = 100;
    const char *filter = NULL;
    double median[NUM_BENCHES], minimum[NUM_BENCHES];
    int ran[NUM_BENCHES];
    size_t bi;
    int i;

    for (i = 1; i < argc; i++) {
        if (strcmp(argv[i], "-count") == 0 && i + 1 < argc) {
            count = atoi(argv[++i]);
        } else if (strcmp(argv[i], "-benchtime") == 0 && i + 1 < argc) {
            benchtime_ms = (uint64_t)strtoull(argv[++i], NULL, 10);
        } else if (strcmp(argv[i], "-filter") == 0 && i + 1 < argc) {
            filter = argv[++i];
        } else {
            fprintf(stderr,
                    "usage: %s [-count N] [-benchtime MS] [-filter TEXT]\n",
                    argv[0]);
            return 2;
        }
    }
    if (count < 1 || count > MAX_REPS || benchtime_ms == 0) {
        fprintf(stderr, "bench_eipc: -count must be 1..%d, -benchtime > 0\n",
                MAX_REPS);
        return 2;
    }

    for (i = 0; i < (int)sizeof(g_data); i++)
        g_data[i] = (uint8_t)(i * 31 + 7);

    for (bi = 0; bi < NUM_BENCHES; bi++) {
        const bench_t *b = &g_benches[bi];
        double ns_op[MAX_REPS];
        uint64_t n;

        ran[bi] = 0;
        if (filter && !strstr(b->name, filter))
            continue;
        n = calibrate(b, benchtime_ms * 1000000ULL);
        for (i = 0; i < count; i++) {
            uint64_t t = b->fn(n);
            ns_op[i] = (double)t / (double)n;
            printf("Benchmark%-25s %12llu %14.1f ns/op\n", b->name,
                   (unsigned long long)n, ns_op[i]);
            fflush(stdout);
        }
        qsort(ns_op, (size_t)count, sizeof(ns_op[0]), cmp_double);
        median[bi] = (count % 2) ? ns_op[count / 2]
                                 : (ns_op[count / 2 - 1] + ns_op[count / 2]) / 2.0;
        minimum[bi] = ns_op[0];
        ran[bi] = 1;
    }

    printf("\nsummary (%d repetitions)\n", count);
    printf("%-34s %14s %14s\n", "benchmark", "median ns/op", "min ns/op");
    for (bi = 0; bi < NUM_BENCHES; bi++) {
        if (ran[bi])
            printf("%-34s %14.1f %14.1f\n", g_benches[bi].name,
                   median[bi], minimum[bi]);
    }

    if (g_tx != EIPC_INVALID_SOCKET)
        eipc_transport_close(g_tx);
    if (g_rx != EIPC_INVALID_SOCKET)
        eipc_transport_close(g_rx);
    return 0;
}
