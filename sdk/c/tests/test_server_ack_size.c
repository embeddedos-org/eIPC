// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

/*
 * eipc_server_send_ack() with a request_id + status too long for one
 * payload, over a real loopback TCP connection read by eipc_client_receive().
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

static const char *key = "ack-size-test-hmac-key-01234";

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

    if (eipc_client_init(c, "ack-size-test-client") != EIPC_OK) return -1;
    if (eipc_client_connect(c, addr, key) != EIPC_OK) return -1;
    if (eipc_server_accept(s, conn) != EIPC_OK) return -1;
    return 0;
}

/* The ack payload was sent empty, with EIPC_OK, when request_id + status
 * did not fit EIPC_MAX_PAYLOAD. Now the largest ack that fits is sent
 * whole, one byte more is EIPC_ERR_FRAME_TOO_LARGE, and nothing goes on
 * the wire for it. */
static int run_ack_too_long(eipc_server_t *s, eipc_conn_t *conn, eipc_client_t *c) {
    static char status[EIPC_MAX_PAYLOAD + 1];
    static eipc_message_t msg;
    const char *rid = "rid-1";
    const char *small = "{\"request_id\":\"rid-1\",\"status\":\"ok\",\"error\":\"\"}";
    const size_t overhead =
        strlen("{\"request_id\":\"\",\"status\":\"\",\"error\":\"\"}") + strlen(rid);
    /* Payload of EIPC_MAX_PAYLOAD - 1 bytes: the largest that fits. */
    const size_t fit = EIPC_MAX_PAYLOAD - 1 - overhead;

    ASSERT(make_pair(s, conn, c) == 0, "loopback pair");

    memset(status, 'a', fit);
    status[fit] = '\0';
    ASSERT(eipc_server_send_ack(conn, rid, status) == EIPC_OK, "largest ack that fits is sent");
    ASSERT(eipc_client_receive(c, &msg) == EIPC_OK, "receive largest ack");
    ASSERT(msg.payload_len == EIPC_MAX_PAYLOAD - 1, "largest ack payload is whole");

    status[fit] = 'a';
    status[fit + 1] = '\0';
    ASSERT(eipc_server_send_ack(conn, rid, status) == EIPC_ERR_FRAME_TOO_LARGE,
           "one byte too long is an error");

    /* Nothing was sent for the failed ack: the next frame is this one. */
    ASSERT(eipc_server_send_ack(conn, rid, "ok") == EIPC_OK, "small ack");
    ASSERT(eipc_client_receive(c, &msg) == EIPC_OK, "receive small ack");
    ASSERT(msg.payload_len == strlen(small) &&
           memcmp(msg.payload, small, msg.payload_len) == 0,
           "next frame is the small ack, not an empty one");
    return 0;
}

static int test_send_ack_too_long_is_error(void) {
    eipc_server_t s;
    eipc_conn_t conn;
    eipc_client_t c;
    int rc;

    memset(&s, 0, sizeof(s));
    memset(&conn, 0, sizeof(conn));
    memset(&c, 0, sizeof(c));
    s.listen_sock = EIPC_INVALID_SOCKET;
    conn.sock = EIPC_INVALID_SOCKET;
    c.sock = EIPC_INVALID_SOCKET;

    rc = run_ack_too_long(&s, &conn, &c);
    eipc_client_close(&c);
    eipc_conn_close(&conn);
    eipc_server_close(&s);
    return rc;
}

int main(void) {
    int p=0,f=0,t=0;
    printf("=== EIPC Server Ack Size Tests ===\n\n");
    RUN(test_send_ack_too_long_is_error);
    printf("\n%d/%d passed, %d failed\n",p,t,f);
    return f>0?1:0;
}
