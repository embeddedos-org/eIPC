// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

/*
 * Wire bytes of every C SDK send path, read straight off a connected socket
 * pair: preamble, exact payload JSON, a header that is exactly what
 * eipc_header_to_json() writes for its own values, and an HMAC-SHA256 over
 * preamble + header + payload that matches the trailing MAC. Size errors
 * must send nothing. A signed frame from each side must also be accepted
 * by the other side's receive.
 */

#include "eipc.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
#define CLOSE_SOCK closesocket
#else
#include <sys/socket.h>
#include <sys/types.h>
#include <unistd.h>
#define CLOSE_SOCK close
#endif

#define ASSERT(c,m) do{if(!(c)){printf("  FAIL: %s (line %d)\n",m,__LINE__);return 1;}}while(0)
#define RUN(fn) do{printf("  %s ... ",#fn);if(fn()==0){printf("PASS\n");p++;}else f++;t++;}while(0)

static const char *key = "roundtrip-hmac-key-0123456789";

/* A connected stream socket pair: socketpair() on POSIX, a loopback TCP
 * connection on Windows (which has no socketpair). */
static int make_pair(eipc_socket_t sv[2]) {
#ifdef _WIN32
    WSADATA wsa;
    SOCKET l;
    struct sockaddr_in a;
    int alen = (int)sizeof(a);

    if (WSAStartup(MAKEWORD(2, 2), &wsa) != 0) return -1;
    l = socket(AF_INET, SOCK_STREAM, 0);
    if (l == INVALID_SOCKET) return -1;
    memset(&a, 0, sizeof(a));
    a.sin_family = AF_INET;
    a.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    a.sin_port = 0;
    if (bind(l, (struct sockaddr *)&a, sizeof(a)) != 0 || listen(l, 1) != 0 ||
        getsockname(l, (struct sockaddr *)&a, &alen) != 0) {
        closesocket(l);
        return -1;
    }
    sv[0] = socket(AF_INET, SOCK_STREAM, 0);
    if (sv[0] == INVALID_SOCKET ||
        connect(sv[0], (struct sockaddr *)&a, sizeof(a)) != 0) {
        closesocket(l);
        return -1;
    }
    sv[1] = accept(l, NULL, NULL);
    closesocket(l);
    return sv[1] == INVALID_SOCKET ? -1 : 0;
#else
    int fds[2];
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, fds) != 0) return -1;
    sv[0] = fds[0];
    sv[1] = fds[1];
    return 0;
#endif
}

static int recv_exact(eipc_socket_t s, uint8_t *buf, size_t len) {
    size_t got = 0;
    while (got < len) {
        int n = recv(s, (char *)(buf + got), (int)(len - got), 0);
        if (n <= 0) return -1;
        got += (size_t)n;
    }
    return 0;
}

typedef struct {
    uint8_t  msg_type;
    uint64_t sequence;
    const char *service_id;
    const char *capability;
    int      priority;
    const char *payload;    /* exact payload bytes */
} want_t;

/* Read one length-prefixed frame from s and check it byte by byte. */
static int check_frame(eipc_socket_t s, const want_t *w) {
    static uint8_t body[EIPC_FRAME_BUF_SIZE];
    uint8_t prefix[4], mac[EIPC_MAC_SIZE];
    char hjson[EIPC_MAX_HEADER + 1], again[EIPC_MAX_HEADER];
    uint32_t len, hl, pl;
    size_t plen = strlen(w->payload), again_len = 0;
    eipc_header_t hdr;

    ASSERT(recv_exact(s, prefix, 4) == 0, "read length prefix");
    len = ((uint32_t)prefix[0] << 24) | ((uint32_t)prefix[1] << 16) |
          ((uint32_t)prefix[2] << 8) | prefix[3];
    ASSERT(len >= EIPC_FRAME_FIXED_SIZE + EIPC_MAC_SIZE && len <= sizeof(body), "frame length");
    ASSERT(recv_exact(s, body, len) == 0, "read frame");

    ASSERT(memcmp(body, "EIPC", 4) == 0, "magic");
    ASSERT(body[4] == 0 && body[5] == EIPC_PROTOCOL_VER, "version");
    ASSERT(body[6] == w->msg_type, "msg_type");
    ASSERT(body[7] == EIPC_FLAG_HMAC, "flags");
    hl = ((uint32_t)body[8] << 24) | ((uint32_t)body[9] << 16) | ((uint32_t)body[10] << 8) | body[11];
    pl = ((uint32_t)body[12] << 24) | ((uint32_t)body[13] << 16) | ((uint32_t)body[14] << 8) | body[15];
    ASSERT(len == EIPC_FRAME_FIXED_SIZE + hl + pl + EIPC_MAC_SIZE, "lengths add up");
    ASSERT(hl > 0 && hl < sizeof(hjson), "header length");

    ASSERT(pl == plen, "payload length");
    ASSERT(memcmp(body + EIPC_FRAME_FIXED_SIZE + hl, w->payload, plen) == 0, "payload bytes");

    memcpy(hjson, body + EIPC_FRAME_FIXED_SIZE, hl);
    hjson[hl] = '\0';
    ASSERT(eipc_header_from_json(hjson, hl, &hdr) == EIPC_OK, "header parses");
    ASSERT(eipc_header_to_json(&hdr, again, sizeof(again), &again_len) == EIPC_OK, "header re-encodes");
    ASSERT(again_len == hl && memcmp(again, hjson, hl) == 0, "header bytes are eipc_header_to_json output");
    ASSERT(strcmp(hdr.service_id, w->service_id) == 0, "header service_id");
    ASSERT(hdr.sequence == w->sequence, "header sequence");
    ASSERT(strcmp(hdr.capability, w->capability) == 0, "header capability");
    ASSERT(hdr.priority == w->priority, "header priority");
    ASSERT(hdr.payload_format == EIPC_PAYLOAD_JSON, "header payload_format");

    eipc_hmac_sign((const uint8_t *)key, strlen(key),
                   body, EIPC_FRAME_FIXED_SIZE + hl + pl, mac);
    ASSERT(memcmp(mac, body + EIPC_FRAME_FIXED_SIZE + hl + pl, EIPC_MAC_SIZE) == 0,
           "MAC is HMAC-SHA256(key, preamble + header + payload)");
    return 0;
}

static eipc_socket_t sv[2];
static eipc_client_t client;
static eipc_conn_t conn;

static int test_client_send_wire_bytes(void) {
    eipc_kv_t args[2];
    eipc_chat_request_t chat;
    static char big[EIPC_MAX_PAYLOAD + 16];
    want_t w;

    memset(&w, 0, sizeof(w));
    w.service_id = "svc-test";
    w.priority = EIPC_PRIORITY_P1;
    w.capability = "";

    ASSERT(eipc_client_send_intent(&client, "open \"x\"", 0.5f) == EIPC_OK, "send_intent");
    w.msg_type = EIPC_MSG_INTENT;
    w.sequence = 1;
    w.payload = "{\"intent\":\"open \\\"x\\\"\",\"confidence\":0.50,\"session_id\":\"\"}";
    if (check_frame(sv[1], &w)) return 1;

    memset(args, 0, sizeof(args));
    strcpy(args[0].key, "path");
    strcpy(args[0].value, "/tmp/a b");
    strcpy(args[1].key, "mode");
    strcpy(args[1].value, "r");
    ASSERT(eipc_client_send_tool_request(&client, "fs.read", args, 2) == EIPC_OK, "send_tool_request");
    w.msg_type = EIPC_MSG_TOOL_REQUEST;
    w.sequence = 2;
    w.payload = "{\"tool\":\"fs.read\",\"args\":{\"path\":\"/tmp/a b\",\"mode\":\"r\"},\"permission\":\"\"}";
    if (check_frame(sv[1], &w)) return 1;

    ASSERT(eipc_client_send_heartbeat(&client) == EIPC_OK, "send_heartbeat");
    w.msg_type = EIPC_MSG_HEARTBEAT;
    w.sequence = 3;
    w.payload = "{\"service\":\"svc-test\",\"status\":\"alive\"}";
    if (check_frame(sv[1], &w)) return 1;

    memset(&chat, 0, sizeof(chat));
    strcpy(chat.session_id, "s-1");
    strcpy(chat.user_prompt, "line\n\"q\"");
    strcpy(chat.model, "m");
    chat.max_tokens = 64;
    ASSERT(eipc_client_send_chat(&client, &chat) == EIPC_OK, "send_chat");
    w.msg_type = EIPC_MSG_CHAT;
    w.sequence = 4;
    w.capability = "ai:chat";
    w.payload = "{\"session_id\":\"s-1\",\"user_prompt\":\"line\\n\\\"q\\\"\",\"model\":\"m\",\"max_tokens\":64}";
    if (check_frame(sv[1], &w)) return 1;

    ASSERT(eipc_client_send_complete(&client, "hi", "s-2") == EIPC_OK, "send_complete");
    w.msg_type = EIPC_MSG_COMPLETE;
    w.sequence = 5;
    w.payload = "{\"session_id\":\"s-2\",\"prompt\":\"hi\",\"model\":\"\",\"max_tokens\":0}";
    if (check_frame(sv[1], &w)) return 1;

    /* Payloads that do not fit in a frame: an error and nothing on the
     * wire (the next frame read is the heartbeat sent after them). */
    memset(big, 'a', EIPC_MAX_PAYLOAD);
    big[EIPC_MAX_PAYLOAD] = '\0';
    ASSERT(eipc_client_send_complete(&client, big, NULL) == EIPC_ERR_FRAME_TOO_LARGE,
           "oversized complete rejected");
    memset(&chat, 0, sizeof(chat));
    memset(chat.user_prompt, '"', sizeof(chat.user_prompt) - 1);
    ASSERT(eipc_client_send_chat(&client, &chat) == EIPC_ERR_FRAME_TOO_LARGE,
           "oversized chat rejected");
    ASSERT(eipc_client_send_heartbeat(&client) == EIPC_OK, "send_heartbeat after errors");
    w.msg_type = EIPC_MSG_HEARTBEAT;
    w.sequence = 8;
    w.capability = "";
    w.payload = "{\"service\":\"svc-test\",\"status\":\"alive\"}";
    if (check_frame(sv[1], &w)) return 1;
    return 0;
}

static int test_server_send_wire_bytes(void) {
    static char big_status[EIPC_MAX_PAYLOAD + 16];
    eipc_message_t msg;
    want_t w;

    memset(&w, 0, sizeof(w));
    w.service_id = "eipc-server";
    w.priority = EIPC_PRIORITY_P0;
    w.capability = "";

    ASSERT(eipc_server_send_ack(&conn, "req-1", "ok") == EIPC_OK, "send_ack");
    w.msg_type = EIPC_MSG_ACK;
    w.sequence = 1;
    w.payload = "{\"request_id\":\"req-1\",\"status\":\"ok\",\"error\":\"\"}";
    if (check_frame(sv[0], &w)) return 1;

    /* An ack whose JSON does not fit is still sent, with an empty payload. */
    memset(big_status, 's', EIPC_MAX_PAYLOAD);
    big_status[EIPC_MAX_PAYLOAD] = '\0';
    ASSERT(eipc_server_send_ack(&conn, NULL, big_status) == EIPC_OK, "oversized ack");
    w.sequence = 2;
    w.payload = "";
    if (check_frame(sv[0], &w)) return 1;

    memset(&msg, 0, sizeof(msg));
    msg.msg_type = EIPC_MSG_CHAT;
    strcpy(msg.source, "src-1");
    strcpy(msg.capability, "cap-1");
    msg.priority = EIPC_PRIORITY_P2;
    memcpy(msg.payload, "{\"k\":1}", 7);
    msg.payload_len = 7;
    ASSERT(eipc_server_send_message(&conn, &msg) == EIPC_OK, "send_message");
    w.msg_type = EIPC_MSG_CHAT;
    w.sequence = 3;
    w.service_id = "src-1";
    w.capability = "cap-1";
    w.priority = EIPC_PRIORITY_P2;
    w.payload = "{\"k\":1}";
    if (check_frame(sv[0], &w)) return 1;

    msg.payload_len = EIPC_MAX_PAYLOAD + 1;
    ASSERT(eipc_server_send_message(&conn, &msg) == EIPC_ERR_FRAME_TOO_LARGE,
           "oversized message rejected");
    return 0;
}

/* Each side's signed frames verify on the other side's receive path. */
static int test_send_receive_roundtrip(void) {
    eipc_message_t msg;

    ASSERT(eipc_client_send_intent(&client, "ping", 1.0f) == EIPC_OK, "client send");
    ASSERT(eipc_server_receive(&conn, &msg) == EIPC_OK, "server receive verifies MAC");
    ASSERT(msg.msg_type == EIPC_MSG_INTENT && strcmp(msg.source, "svc-test") == 0, "server got intent");

    ASSERT(eipc_server_send_ack(&conn, "req-9", "done") == EIPC_OK, "server send");
    ASSERT(eipc_client_receive(&client, &msg) == EIPC_OK, "client receive verifies MAC");
    ASSERT(msg.msg_type == EIPC_MSG_ACK && strcmp(msg.source, "eipc-server") == 0, "client got ack");
    ASSERT(msg.payload_len == strlen("{\"request_id\":\"req-9\",\"status\":\"done\",\"error\":\"\"}") &&
           memcmp(msg.payload, "{\"request_id\":\"req-9\",\"status\":\"done\",\"error\":\"\"}",
                  msg.payload_len) == 0, "ack payload");
    return 0;
}

int main(void) {
    int p = 0, f = 0, t = 0;
    printf("=== EIPC Send Round-trip Tests ===\n\n");
    if (make_pair(sv) != 0) {
        printf("  FAIL: could not create a connected socket pair\n");
        return 1;
    }
    eipc_client_init(&client, "svc-test");
    client.sock = sv[0];
    client.connected = true;
    memcpy(client.hmac_key, key, strlen(key));
    client.hmac_key_len = (uint32_t)strlen(key);
    memset(&conn, 0, sizeof(conn));
    conn.sock = sv[1];
    memcpy(conn.hmac_key, key, strlen(key));
    conn.hmac_key_len = (uint32_t)strlen(key);

    RUN(test_client_send_wire_bytes);
    RUN(test_server_send_wire_bytes);
    RUN(test_send_receive_roundtrip);

    CLOSE_SOCK(sv[0]);
    CLOSE_SOCK(sv[1]);
    printf("\n%d/%d passed, %d failed\n", p, t, f);
    return f > 0 ? 1 : 0;
}
