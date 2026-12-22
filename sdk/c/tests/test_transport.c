// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023
/**
 * @file test_transport.c
 * @brief Unit tests for EIPC transport layer
 */
#include <stdio.h>
#include <string.h>
#include <stdlib.h>
#include <assert.h>
#include "eipc_types.h"
#include "eipc.h"

#if !defined(_WIN32)
#include <sys/socket.h>
#include <sys/types.h>
#include <pthread.h>
#include <unistd.h>
#else
#include <ws2tcpip.h>
#endif

static int passed = 0;
#define PASS(name) do { printf("[PASS] %s\n", name); passed++; } while(0)

/* ---- Tests ---- */
static void test_timestamp_now(void) {
    char buf[EIPC_TIMESTAMP_MAX];
    memset(buf, 0, sizeof(buf));
    eipc_timestamp_now(buf, sizeof(buf));
    assert(strlen(buf) > 0);
    PASS("timestamp_now");
}

static void test_generate_request_id(void) {
    char buf[EIPC_REQUEST_ID_MAX];
    memset(buf, 0, sizeof(buf));
    eipc_generate_request_id(buf, sizeof(buf));
    assert(strlen(buf) > 0);
    PASS("generate_request_id");
}

static void test_request_ids_unique(void) {
    char id1[EIPC_REQUEST_ID_MAX], id2[EIPC_REQUEST_ID_MAX];
    eipc_generate_request_id(id1, sizeof(id1));
    eipc_generate_request_id(id2, sizeof(id2));
    assert(strcmp(id1, id2) != 0);
    PASS("request_ids_unique");
}

static void test_client_init(void) {
    eipc_client_t client;
    memset(&client, 0, sizeof(client));
    eipc_status_t rc = eipc_client_init(&client, "test-service");
    assert(rc == EIPC_OK);
    assert(strcmp(client.service_id, "test-service") == 0);
    assert(client.connected == false);
    assert(client.sequence == 0);
    PASS("client_init");
}

static void test_server_init(void) {
    eipc_server_t server;
    memset(&server, 0, sizeof(server));
    eipc_status_t rc = eipc_server_init(&server);
    assert(rc == EIPC_OK);
    PASS("server_init");
}

static void test_header_json_roundtrip(void) {
    eipc_header_t hdr;
    memset(&hdr, 0, sizeof(hdr));
    strncpy(hdr.service_id, "eai-agent", EIPC_SERVICE_ID_MAX - 1);
    strncpy(hdr.session_id, "sess-001", EIPC_SESSION_ID_MAX - 1);
    strncpy(hdr.request_id, "req-001", EIPC_REQUEST_ID_MAX - 1);
    hdr.sequence = 42;
    hdr.priority = EIPC_PRIORITY_P1;
    strncpy(hdr.capability, "tool_exec", EIPC_CAPABILITY_MAX - 1);

    char json[EIPC_MAX_HEADER];
    size_t written = 0;
    eipc_status_t rc = eipc_header_to_json(&hdr, json, sizeof(json), &written);
    assert(rc == EIPC_OK);
    assert(written == strlen(json));
    assert(strstr(json, "eai-agent") != NULL);
    assert(strstr(json, "sess-001") != NULL);

    eipc_header_t parsed;
    memset(&parsed, 0, sizeof(parsed));
    rc = eipc_header_from_json(json, strlen(json), &parsed);
    assert(rc == EIPC_OK);
    assert(strcmp(parsed.service_id, "eai-agent") == 0);
    assert(parsed.sequence == 42);
    PASS("header_json_roundtrip");
}

static void test_intent_json_roundtrip(void) {
    eipc_intent_event_t ev;
    memset(&ev, 0, sizeof(ev));
    strncpy(ev.intent, "move_cursor", EIPC_INTENT_MAX - 1);
    ev.confidence = 0.95f;
    strncpy(ev.session_id, "sess-002", EIPC_SESSION_ID_MAX - 1);

    char json[1024];
    size_t written = 0;
    eipc_status_t rc = eipc_intent_to_json(&ev, json, sizeof(json), &written);
    assert(rc == EIPC_OK);
    assert(strstr(json, "move_cursor") != NULL);

    eipc_intent_event_t parsed;
    memset(&parsed, 0, sizeof(parsed));
    rc = eipc_intent_from_json(json, strlen(json), &parsed);
    assert(rc == EIPC_OK);
    assert(strcmp(parsed.intent, "move_cursor") == 0);
    assert(parsed.confidence > 0.9f);
    PASS("intent_json_roundtrip");
}

static void test_ack_json_roundtrip(void) {
    eipc_ack_event_t ack;
    memset(&ack, 0, sizeof(ack));
    strncpy(ack.request_id, "req-123", EIPC_REQUEST_ID_MAX - 1);
    strncpy(ack.status, "success", 31);

    char json[512];
    size_t written = 0;
    eipc_status_t rc = eipc_ack_to_json(&ack, json, sizeof(json), &written);
    assert(rc == EIPC_OK);

    eipc_ack_event_t parsed;
    memset(&parsed, 0, sizeof(parsed));
    rc = eipc_ack_from_json(json, strlen(json), &parsed);
    assert(rc == EIPC_OK);
    assert(strcmp(parsed.request_id, "req-123") == 0);
    assert(strcmp(parsed.status, "success") == 0);
    PASS("ack_json_roundtrip");
}

static void test_kv_struct_sizes(void) {
    assert(sizeof(eipc_kv_t) == EIPC_KV_KEY_MAX + EIPC_KV_VALUE_MAX);
    PASS("kv_struct_sizes");
}

static void test_transport_constants(void) {
    assert(EIPC_SERVICE_ID_MAX == 64);
    assert(EIPC_SESSION_ID_MAX == 64);
    assert(EIPC_REQUEST_ID_MAX == 64);
    assert(EIPC_CAPABILITY_MAX == 64);
    assert(EIPC_TIMESTAMP_MAX == 40);
    assert(EIPC_MAX_ARGS == 16);
    PASS("transport_constants");
}

static void test_wire_ceiling_constants(void) {
    /* Shared with Go: MaxFrameSize (1 MiB header + payload) + 16-byte
     * preamble + 32-byte MAC = 1,048,624 bytes on the wire
     * (Go transport/maxEncodedFrameSize). */
    assert(EIPC_MAX_WIRE_FRAME ==
           EIPC_MAX_FRAME + EIPC_FRAME_FIXED_SIZE + EIPC_MAC_SIZE);
    assert(EIPC_MAX_WIRE_FRAME == 1048624);
    PASS("wire_ceiling_constants");
}

/* ---- Wire bytes of eipc_transport_send_frame ----
 * A connected stream pair that works on every platform the SDK builds for:
 * socketpair() on POSIX, a 127.0.0.1 TCP connection (made with the SDK's
 * own listen/connect/accept) on Windows, which has no socketpair(). */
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

static void recv_exact(eipc_socket_t s, uint8_t *buf, size_t len) {
    size_t got = 0;
    while (got < len) {
        int n = recv(s, (char *)(buf + got), (int)(len - got), 0);
        assert(n > 0);
        got += (size_t)n;
    }
}

/* After the sender is closed, the receiver must see end-of-stream: no
 * bytes beyond what the test already read. */
static void assert_stream_drained(eipc_socket_t s) {
    uint8_t extra;
    assert(recv(s, (char *)&extra, 1, 0) == 0);
}

static void make_signed_frame(eipc_frame_t *frame) {
    const char *hdr = "{\"service_id\":\"wire\"}";
    size_t i;
    memset(frame, 0, sizeof(*frame));
    frame->version = EIPC_PROTOCOL_VER;
    frame->msg_type = EIPC_MSG_INTENT;
    frame->flags = EIPC_FLAG_HMAC;
    memcpy(frame->header, hdr, strlen(hdr));
    frame->header_len = (uint32_t)strlen(hdr);
    for (i = 0; i < 1000; i++)
        frame->payload[i] = (uint8_t)(i * 7 + 1);
    frame->payload_len = 1000;
    for (i = 0; i < EIPC_MAC_SIZE; i++)
        frame->mac[i] = (uint8_t)(0xA0 + i);
}

/* The bytes on the wire are exactly a 4-byte big-endian length followed by
 * eipc_frame_encode() output, and nothing else. */
static void test_send_frame_wire_bytes(void) {
    eipc_socket_t sv[2];
    eipc_frame_t frame;
    uint8_t expected[EIPC_FRAME_BUF_SIZE + 4];
    uint8_t got[EIPC_FRAME_BUF_SIZE + 4];
    size_t enc_len = 0;

    make_signed_frame(&frame);
    assert(eipc_frame_encode(&frame, expected + 4, EIPC_FRAME_BUF_SIZE,
                             &enc_len) == EIPC_OK);
    expected[0] = (uint8_t)(enc_len >> 24);
    expected[1] = (uint8_t)(enc_len >> 16);
    expected[2] = (uint8_t)(enc_len >> 8);
    expected[3] = (uint8_t)enc_len;

    make_stream_pair(sv);
    assert(eipc_transport_send_frame(sv[0], &frame) == EIPC_OK);
    eipc_transport_close(sv[0]);
    recv_exact(sv[1], got, enc_len + 4);
    assert(memcmp(got, expected, enc_len + 4) == 0);
    assert_stream_drained(sv[1]);
    eipc_transport_close(sv[1]);
    PASS("send_frame_wire_bytes");
}

/* A frame eipc_frame_encode() rejects fails with the encoder's error and
 * writes nothing at all (not even the length prefix). */
static void test_send_frame_encode_error_writes_nothing(void) {
    eipc_socket_t sv[2];
    eipc_frame_t frame;

    make_signed_frame(&frame);
    frame.header_len = EIPC_MAX_HEADER + 1;
    make_stream_pair(sv);
    assert(eipc_transport_send_frame(sv[0], &frame) == EIPC_ERR_FRAME_TOO_LARGE);
    assert(eipc_transport_send_frame(sv[0], NULL) == EIPC_ERR_INVALID);
    eipc_transport_close(sv[0]);
    assert_stream_drained(sv[1]);
    eipc_transport_close(sv[1]);
    PASS("send_frame_encode_error_writes_nothing");
}

/* A failed write is reported as EIPC_ERR_IO. */
static void test_send_frame_io_error(void) {
    eipc_frame_t frame;
    make_signed_frame(&frame);
    assert(eipc_transport_send_frame(EIPC_INVALID_SOCKET, &frame) == EIPC_ERR_IO);
    PASS("send_frame_io_error");
}

#if !defined(_WIN32)
/* Writer thread: pushes a whole buffer into one end of a socketpair so the
 * reader under test can drain it concurrently. A 1 MiB frame does not fit
 * in a socket buffer, so a single-threaded write-then-read would deadlock. */
struct writer_arg {
    int fd;
    const uint8_t *data;
    size_t len;
};

static void *writer_thread(void *arg) {
    struct writer_arg *w = (struct writer_arg *)arg;
    size_t sent = 0;
    while (sent < w->len) {
        ssize_t n = send(w->fd, (const char *)(w->data + sent), w->len - sent, 0);
        assert(n > 0);
        sent += (size_t)n;
    }
    return NULL;
}

/* Build a length-prefixed wire frame: 4-byte big-endian length, then a valid
 * empty-body preamble (magic, version 1, no flags, header_len = 0,
 * payload_len = 0) followed by zero padding to the requested wire length.
 * The padding is ignored by eipc_frame_decode; what this exercises is the
 * receiver's length-prefix ceiling, not a 1 MiB payload — the C struct caps
 * header at 1024 and payload at 4096, so the C side can never emit a
 * max-size frame itself. */
static uint8_t *build_wire_frame(uint32_t wire_len, size_t *out_total) {
    uint8_t *buf = (uint8_t *)malloc((size_t)wire_len + 4);
    assert(buf != NULL);
    buf[0] = (uint8_t)(wire_len >> 24);
    buf[1] = (uint8_t)(wire_len >> 16);
    buf[2] = (uint8_t)(wire_len >> 8);
    buf[3] = (uint8_t)wire_len;
    memset(buf + 4, 0, wire_len);
    buf[4] = 0x45; buf[5] = 0x49; buf[6] = 0x50; buf[7] = 0x43; /* "EIPC" */
    buf[8] = 0; buf[9] = 1; /* protocol version 1 */
    /* msg_type, flags, header_len, payload_len are all zero. */
    *out_total = (size_t)wire_len + 4;
    return buf;
}

/* A wire frame exactly at the shared ceiling (1 MiB header + payload worth
 * of wire length) must be accepted: before the fix the receiver capped the
 * length prefix at EIPC_MAX_FRAME (1 MiB) and rejected it with
 * EIPC_ERR_FRAME_TOO_LARGE. */
static void test_recv_frame_accepts_max_wire_length(void) {
    int sv[2];
    assert(socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);

    size_t total = 0;
    uint8_t *wire = build_wire_frame(EIPC_MAX_WIRE_FRAME, &total);
    struct writer_arg warg = { sv[0], wire, total };
    pthread_t writer;
    assert(pthread_create(&writer, NULL, writer_thread, &warg) == 0);

    eipc_frame_t frame;
    memset(&frame, 0, sizeof(frame));
    eipc_status_t rc = eipc_transport_recv_frame(sv[1], &frame);
    assert(rc == EIPC_OK);
    assert(frame.header_len == 0);
    assert(frame.payload_len == 0);

    pthread_join(writer, NULL);
    free(wire);
    close(sv[0]);
    close(sv[1]);
    PASS("recv_frame_accepts_max_wire_length");
}

/* One byte over the shared ceiling must be rejected before anything is
 * allocated or read for the body — only the length prefix is sent. */
static void test_recv_frame_rejects_one_byte_over_max_wire_length(void) {
    int sv[2];
    assert(socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);

    uint8_t prefix[4];
    uint32_t over = EIPC_MAX_WIRE_FRAME + 1;
    prefix[0] = (uint8_t)(over >> 24);
    prefix[1] = (uint8_t)(over >> 16);
    prefix[2] = (uint8_t)(over >> 8);
    prefix[3] = (uint8_t)over;
    struct writer_arg warg = { sv[0], prefix, sizeof(prefix) };
    pthread_t writer;
    assert(pthread_create(&writer, NULL, writer_thread, &warg) == 0);

    eipc_frame_t frame;
    memset(&frame, 0, sizeof(frame));
    eipc_status_t rc = eipc_transport_recv_frame(sv[1], &frame);
    assert(rc == EIPC_ERR_FRAME_TOO_LARGE);

    pthread_join(writer, NULL);
    close(sv[0]);
    close(sv[1]);
    PASS("recv_frame_rejects_one_byte_over_max_wire_length");
}

/* ---- HMAC fail-closed regression tests (#97) ----
 * A keyed endpoint must reject a frame whose sender omitted
 * EIPC_FLAG_HMAC, mirroring the Go core's verifyFrameIntegrity.
 * Before the fix, verification was gated on that sender-controlled
 * flag, so the unsigned frames below were accepted. */

static const char *hmac_test_key = "test-hmac-key-0123456789";

static void send_test_frame(int fd, bool sign) {
    eipc_header_t hdr;
    eipc_frame_t frame;
    char header_json[EIPC_MAX_HEADER];
    size_t written = 0;

    memset(&hdr, 0, sizeof(hdr));
    strncpy(hdr.service_id, "peer", sizeof(hdr.service_id) - 1);
    strncpy(hdr.request_id, "req-hmac", sizeof(hdr.request_id) - 1);
    hdr.priority = EIPC_PRIORITY_P0;
    assert(eipc_header_to_json(&hdr, header_json, sizeof(header_json),
                               &written) == EIPC_OK);

    memset(&frame, 0, sizeof(frame));
    frame.version = EIPC_PROTOCOL_VER;
    frame.msg_type = EIPC_MSG_ACK;
    memcpy(frame.header, header_json, written);
    frame.header_len = (uint32_t)written;
    memcpy(frame.payload, "{}", 2);
    frame.payload_len = 2;

    if (sign) {
        uint8_t signable[EIPC_FRAME_BUF_SIZE];
        size_t signable_len;
        frame.flags = EIPC_FLAG_HMAC;
        signable_len = eipc_frame_signable_bytes(&frame, signable,
                                                 sizeof(signable));
        assert(signable_len > 0);
        eipc_hmac_sign((const uint8_t *)hmac_test_key, strlen(hmac_test_key),
                       signable, signable_len, frame.mac);
    }
    assert(eipc_transport_send_frame(fd, &frame) == EIPC_OK);
}

static void test_server_receive_rejects_unsigned_frame(void) {
    int sv[2];
    eipc_conn_t conn;
    eipc_message_t msg;
    assert(socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);

    memset(&conn, 0, sizeof(conn));
    conn.sock = sv[1];
    memcpy(conn.hmac_key, hmac_test_key, strlen(hmac_test_key));
    conn.hmac_key_len = (uint32_t)strlen(hmac_test_key);

    /* Unsigned frame to a keyed server connection: rejected. */
    send_test_frame(sv[0], false);
    assert(eipc_server_receive(&conn, &msg) == EIPC_ERR_AUTH);

    /* The same frame, signed with the endpoint's key: accepted. */
    send_test_frame(sv[0], true);
    assert(eipc_server_receive(&conn, &msg) == EIPC_OK);
    assert(strcmp(msg.source, "peer") == 0);
    assert(msg.payload_len == 2);

    close(sv[0]);
    close(sv[1]);
    PASS("server_receive_rejects_unsigned_frame");
}

static void test_client_receive_rejects_unsigned_frame(void) {
    int sv[2];
    eipc_client_t client;
    eipc_message_t msg;
    assert(socketpair(AF_UNIX, SOCK_STREAM, 0, sv) == 0);

    memset(&client, 0, sizeof(client));
    assert(eipc_client_init(&client, "test-client") == EIPC_OK);
    client.sock = sv[1];
    client.connected = true;
    memcpy(client.hmac_key, hmac_test_key, strlen(hmac_test_key));
    client.hmac_key_len = (uint32_t)strlen(hmac_test_key);

    /* Unsigned frame to a keyed client: rejected. */
    send_test_frame(sv[0], false);
    assert(eipc_client_receive(&client, &msg) == EIPC_ERR_AUTH);

    /* The same frame, signed with the endpoint's key: accepted. */
    send_test_frame(sv[0], true);
    assert(eipc_client_receive(&client, &msg) == EIPC_OK);
    assert(strcmp(msg.source, "peer") == 0);
    assert(msg.payload_len == 2);

    close(sv[0]);
    close(sv[1]);
    PASS("client_receive_rejects_unsigned_frame");
}

#endif /* !defined(_WIN32) */

int main(void) {
    printf("=== eipc Transport Tests ===\n");
    test_timestamp_now();
    test_generate_request_id();
    test_request_ids_unique();
    test_client_init();
    test_server_init();
    test_header_json_roundtrip();
    test_intent_json_roundtrip();
    test_ack_json_roundtrip();
    test_kv_struct_sizes();
    test_transport_constants();
    test_wire_ceiling_constants();
    test_send_frame_wire_bytes();
    test_send_frame_encode_error_writes_nothing();
    test_send_frame_io_error();
#if !defined(_WIN32)
    test_recv_frame_accepts_max_wire_length();
    test_recv_frame_rejects_one_byte_over_max_wire_length();
    test_server_receive_rejects_unsigned_frame();
    test_client_receive_rejects_unsigned_frame();
#else
    printf("[SKIP] socketpair tests (POSIX only)\n");
#endif
    printf("\n=== ALL %d TESTS PASSED ===\n", passed);
    return 0;
}
