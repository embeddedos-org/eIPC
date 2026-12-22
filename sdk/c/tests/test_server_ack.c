// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

/*
 * eipc_server_send_ack() over a real loopback TCP connection: the client
 * side receives the signed ack with eipc_client_receive() and reads it back
 * with eipc_ack_from_json(), exactly as eipc_easy does.
 */

#include "eipc.h"
#include <stdio.h>
#include <string.h>

#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
typedef int eipc_test_socklen_t;
#else
#include <sys/socket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
typedef socklen_t eipc_test_socklen_t;
#endif

#define ASSERT(c,m) do{if(!(c)){printf("  FAIL: %s (line %d)\n",m,__LINE__);return 1;}}while(0)
#define RUN(fn) do{printf("  %s ... ",#fn);if(fn()==0){printf("PASS\n");p++;}else f++;t++;}while(0)

static const char *key = "ack-test-hmac-key-0123456789";

/* A connected server conn and client on 127.0.0.1, on a port the OS picks. */
static int make_pair(eipc_server_t *s, eipc_conn_t *conn, eipc_client_t *c) {
    struct sockaddr_in a;
    eipc_test_socklen_t alen = (eipc_test_socklen_t)sizeof(a);
    char addr[64];

    if (eipc_server_init(s) != EIPC_OK) return -1;
    if (eipc_server_listen(s, "127.0.0.1:0", key) != EIPC_OK) return -1;
    memset(&a, 0, sizeof(a));
    if (getsockname(s->listen_sock, (struct sockaddr *)&a, &alen) != 0) return -1;
    snprintf(addr, sizeof(addr), "127.0.0.1:%u", (unsigned)ntohs(a.sin_port));

    if (eipc_client_init(c, "ack-test-client") != EIPC_OK) return -1;
    if (eipc_client_connect(c, addr, key) != EIPC_OK) return -1;
    if (eipc_server_accept(s, conn) != EIPC_OK) return -1;
    return 0;
}

static void close_pair(eipc_server_t *s, eipc_conn_t *conn, eipc_client_t *c) {
    eipc_client_close(c);
    eipc_conn_close(conn);
    eipc_server_close(s);
}

/* Send an ack and read it back as the client sees it. */
static int ack_roundtrip(const char *request_id, const char *status, eipc_ack_t *out) {
    eipc_server_t s;
    eipc_conn_t conn;
    eipc_client_t c;
    eipc_message_t msg;
    char json[EIPC_MAX_PAYLOAD + 1];
    int rc = -1;

    if (make_pair(&s, &conn, &c) == 0 &&
        eipc_server_send_ack(&conn, request_id, status) == EIPC_OK &&
        eipc_client_receive(&c, &msg) == EIPC_OK &&
        msg.msg_type == EIPC_MSG_ACK && msg.payload_len > 0) {
        memcpy(json, msg.payload, msg.payload_len);
        json[msg.payload_len] = '\0';
        if (eipc_ack_from_json(json, msg.payload_len, out) == EIPC_OK)
            rc = 0;
    }
    close_pair(&s, &conn, &c);
    return rc;
}

/* The ack payload wrote request_id and status unescaped, so a quote ended
 * the JSON string early and the rest was read back as keys. */
static int test_send_ack_escapes_fields(void) {
    eipc_ack_t ack;
    const char *rid = "r\",\"status\":\"ok";
    const char *status = "failed \"x\" \\ y";

    ASSERT(ack_roundtrip(rid, status, &ack) == 0, "ack sent and received");
    ASSERT(strcmp(ack.request_id, rid) == 0, "request_id round-trips");
    ASSERT(strcmp(ack.status, status) == 0, "status round-trips, not the injected \"ok\"");
    ASSERT(ack.error[0] == '\0', "error empty");
    return 0;
}

static int test_ack_to_json_escapes_fields(void) {
    eipc_ack_t ack, parsed;
    char json[1024];
    size_t written = 0;

    memset(&ack, 0, sizeof(ack));
    strncpy(ack.request_id, "r\",\"status\":\"ok", sizeof(ack.request_id) - 1);
    strncpy(ack.status, "bad \"s\"\n", sizeof(ack.status) - 1);
    ASSERT(eipc_ack_to_json(&ack, json, sizeof(json), &written) == EIPC_OK, "serialize");
    ASSERT(eipc_ack_from_json(json, written, &parsed) == EIPC_OK, "deserialize");
    ASSERT(strcmp(parsed.request_id, ack.request_id) == 0, "request_id round-trips");
    ASSERT(strcmp(parsed.status, ack.status) == 0, "status round-trips");

    /* Fields full of characters that need escaping are not cut short. */
    memset(ack.request_id, '"', sizeof(ack.request_id) - 1);
    memset(ack.status, '\\', sizeof(ack.status) - 1);
    ASSERT(eipc_ack_to_json(&ack, json, sizeof(json), &written) == EIPC_OK, "serialize full");
    ASSERT(eipc_ack_from_json(json, written, &parsed) == EIPC_OK, "deserialize full");
    ASSERT(strcmp(parsed.request_id, ack.request_id) == 0, "full request_id round-trips");
    ASSERT(strcmp(parsed.status, ack.status) == 0, "full status round-trips");
    return 0;
}

int main(void) {
    int p=0,f=0,t=0;
    printf("=== EIPC Server Ack Tests ===\n\n");
    RUN(test_ack_to_json_escapes_fields);
    RUN(test_send_ack_escapes_fields);
    printf("\n%d/%d passed, %d failed\n",p,t,f);
    return f>0?1:0;
}
