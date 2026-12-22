// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

/*
 * eipc_transport_recv_frame(): body sizes on both sides of
 * EIPC_FRAME_BUF_SIZE, trailing bytes after the encoded frame, stream
 * sync across frames, and the error paths. Runs on POSIX (socketpair)
 * and on Windows (127.0.0.1 TCP pair). The 1 MiB ceiling tests live in
 * test_transport.c.
 */

#include "eipc.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#if !defined(_WIN32)
#include <sys/socket.h>
#else
#include <ws2tcpip.h>
#endif

static int passed = 0;
#define PASS(name) do { printf("[PASS] %s\n", name); passed++; } while(0)

static void make_stream_pair(eipc_socket_t sv[2]) {
#if !defined(_WIN32)
    int fds[2];
    assert(socketpair(AF_UNIX, SOCK_STREAM, 0, fds) == 0);
    sv[0] = fds[0];
    sv[1] = fds[1];
#else
    eipc_socket_t ls;
    struct sockaddr_in addr;
    int addr_len = (int)sizeof(addr);
    char address[64];
    assert(eipc_transport_listen(&ls, "127.0.0.1:0") == EIPC_OK);
    memset(&addr, 0, sizeof(addr));
    assert(getsockname(ls, (struct sockaddr *)&addr, &addr_len) == 0);
    snprintf(address, sizeof(address), "127.0.0.1:%u",
             (unsigned)ntohs(addr.sin_port));
    assert(eipc_transport_connect(&sv[0], address) == EIPC_OK);
    assert(eipc_transport_accept(ls, &sv[1], NULL, 0) == EIPC_OK);
    eipc_transport_close(ls);
#endif
}

static void send_raw(eipc_socket_t s, const uint8_t *p, size_t len) {
    while (len > 0) {
        int n = send(s, (const char *)p, (int)len, 0);
        assert(n > 0);
        p += n;
        len -= (size_t)n;
    }
}

static void make_frame(eipc_frame_t *frame, uint8_t seed) {
    uint32_t i;
    memset(frame, 0, sizeof(*frame));
    frame->version = EIPC_PROTOCOL_VER;
    frame->msg_type = EIPC_MSG_INTENT;
    frame->flags = EIPC_FLAG_HMAC;
    frame->header_len = 40;
    for (i = 0; i < frame->header_len; i++)
        frame->header[i] = (uint8_t)(seed + i);
    frame->payload_len = 300;
    for (i = 0; i < frame->payload_len; i++)
        frame->payload[i] = (uint8_t)(seed * 3 + i);
    for (i = 0; i < EIPC_MAC_SIZE; i++)
        frame->mac[i] = (uint8_t)(seed ^ i);
}

/* Sends prefix(wire_len) + encode(frame) + zero padding up to wire_len. */
static void send_padded(eipc_socket_t s, const eipc_frame_t *frame,
                        size_t wire_len) {
    uint8_t *buf = (uint8_t *)calloc(1, wire_len + 4);
    size_t enc_len = 0;
    assert(buf != NULL);
    assert(eipc_frame_encode(frame, buf + 4, EIPC_FRAME_BUF_SIZE,
                             &enc_len) == EIPC_OK);
    assert(enc_len <= wire_len);
    buf[0] = (uint8_t)(wire_len >> 24);
    buf[1] = (uint8_t)(wire_len >> 16);
    buf[2] = (uint8_t)(wire_len >> 8);
    buf[3] = (uint8_t)wire_len;
    send_raw(s, buf, wire_len + 4);
    free(buf);
}

static void assert_frames_equal(const eipc_frame_t *a, const eipc_frame_t *b) {
    assert(a->version == b->version);
    assert(a->msg_type == b->msg_type);
    assert(a->flags == b->flags);
    assert(a->header_len == b->header_len);
    assert(memcmp(a->header, b->header, a->header_len) == 0);
    assert(a->payload_len == b->payload_len);
    assert(memcmp(a->payload, b->payload, a->payload_len) == 0);
    assert(memcmp(a->mac, b->mac, EIPC_MAC_SIZE) == 0);
}

/* Wire lengths at and around EIPC_FRAME_BUF_SIZE, each followed on the
 * same stream by an exact-length frame: the trailing padding must be
 * consumed and ignored, and the next frame must decode intact. */
static void test_recv_padded_lengths_keep_stream_sync(void) {
    const size_t lens[] = {
        0,  /* exact encoded length, filled in below */
        EIPC_FRAME_BUF_SIZE - 1,
        EIPC_FRAME_BUF_SIZE,
        EIPC_FRAME_BUF_SIZE + 1,
        3 * EIPC_FRAME_BUF_SIZE,
    };
    eipc_socket_t sv[2];
    eipc_frame_t a, b, out;
    uint8_t tmp[EIPC_FRAME_BUF_SIZE];
    size_t enc_len = 0, i;

    make_frame(&a, 1);
    make_frame(&b, 2);
    assert(eipc_frame_encode(&a, tmp, sizeof(tmp), &enc_len) == EIPC_OK);
    make_stream_pair(sv);
    for (i = 0; i < sizeof(lens) / sizeof(lens[0]); i++) {
        size_t wire_len = lens[i] ? lens[i] : enc_len;
        send_padded(sv[0], &a, wire_len);
        send_padded(sv[0], &b, enc_len);
        assert(eipc_transport_recv_frame(sv[1], &out) == EIPC_OK);
        assert_frames_equal(&out, &a);
        assert(eipc_transport_recv_frame(sv[1], &out) == EIPC_OK);
        assert_frames_equal(&out, &b);
    }
    eipc_transport_close(sv[0]);
    eipc_transport_close(sv[1]);
    PASS("recv_padded_lengths_keep_stream_sync");
}

/* A zero-length or too-short body is a protocol error (the body is still
 * consumed, so the stream stays in sync). */
static void test_recv_short_bodies(void) {
    eipc_socket_t sv[2];
    eipc_frame_t a, out;
    const uint8_t zero_len[4] = { 0, 0, 0, 0 };
    const uint8_t five[4 + 5] = { 0, 0, 0, 5, 'E', 'I', 'P', 'C', 0 };
    uint8_t tmp[EIPC_FRAME_BUF_SIZE];
    size_t enc_len = 0;

    make_frame(&a, 3);
    assert(eipc_frame_encode(&a, tmp, sizeof(tmp), &enc_len) == EIPC_OK);
    make_stream_pair(sv);
    send_raw(sv[0], zero_len, sizeof(zero_len));
    send_raw(sv[0], five, sizeof(five));
    send_padded(sv[0], &a, enc_len);
    assert(eipc_transport_recv_frame(sv[1], &out) == EIPC_ERR_PROTOCOL);
    assert(eipc_transport_recv_frame(sv[1], &out) == EIPC_ERR_PROTOCOL);
    assert(eipc_transport_recv_frame(sv[1], &out) == EIPC_OK);
    assert_frames_equal(&out, &a);
    eipc_transport_close(sv[0]);
    eipc_transport_close(sv[1]);
    PASS("recv_short_bodies");
}

/* Peer closes mid-body, on both the stack-sized and the heap-sized path:
 * EIPC_ERR_IO. Also a closed stream before any prefix byte. */
static void test_recv_truncated_body_is_io_error(void) {
    const uint32_t claimed[] = { 100, EIPC_FRAME_BUF_SIZE + 100 };
    size_t i;

    for (i = 0; i < sizeof(claimed) / sizeof(claimed[0]); i++) {
        eipc_socket_t sv[2];
        eipc_frame_t out;
        uint8_t partial[4 + 50];
        memset(partial, 0, sizeof(partial));
        partial[0] = (uint8_t)(claimed[i] >> 24);
        partial[1] = (uint8_t)(claimed[i] >> 16);
        partial[2] = (uint8_t)(claimed[i] >> 8);
        partial[3] = (uint8_t)claimed[i];
        make_stream_pair(sv);
        send_raw(sv[0], partial, sizeof(partial));
        eipc_transport_close(sv[0]);
        assert(eipc_transport_recv_frame(sv[1], &out) == EIPC_ERR_IO);
        assert(eipc_transport_recv_frame(sv[1], &out) == EIPC_ERR_IO);
        eipc_transport_close(sv[1]);
    }
    {
        eipc_frame_t out;
        assert(eipc_transport_recv_frame(EIPC_INVALID_SOCKET, NULL) == EIPC_ERR_INVALID);
        assert(eipc_transport_recv_frame(EIPC_INVALID_SOCKET, &out) == EIPC_ERR_IO);
    }
    PASS("recv_truncated_body_is_io_error");
}

int main(void) {
    printf("=== eipc recv_frame Tests ===\n");
    test_recv_padded_lengths_keep_stream_sync();
    test_recv_short_bodies();
    test_recv_truncated_body_is_io_error();
    printf("\n=== ALL %d TESTS PASSED ===\n", passed);
    return 0;
}
