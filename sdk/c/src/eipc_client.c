// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

/*
 * EIPC High-level Client API
 */

#include "eipc.h"

#include <string.h>
#include <stdio.h>
#include <stdlib.h>
#include <time.h>

/* --------------- utility implementations --------------- */

/* RFC 3339 UTC ("2026-11-17T09:30:00Z"): the form the Go endpoints
 * write and read back with time.Parse(time.RFC3339Nano, ...). */
void eipc_timestamp_now(char *buf, size_t buf_size) {
    time_t now;
    const struct tm *utc;

    if (!buf || buf_size == 0) return;
    buf[0] = '\0';
    now = time(NULL);
    utc = gmtime(&now);
    if (!utc) return;
    if (strftime(buf, buf_size, "%Y-%m-%dT%H:%M:%SZ", utc) == 0)
        buf[0] = '\0';
}

void eipc_generate_request_id(char *buf, size_t buf_size) {
    if (!buf || buf_size == 0) return;
    snprintf(buf, buf_size, "req-%08lx-%04x",
             (unsigned long)time(NULL),
             (unsigned)(rand() & 0xFFFF));
}

/* --------------- helpers --------------- */

static void fill_header(eipc_header_t *h,
                        const char *service_id,
                        uint64_t sequence) {
    memset(h, 0, sizeof(*h));
    strncpy(h->service_id, service_id, sizeof(h->service_id) - 1);
    h->service_id[sizeof(h->service_id) - 1] = '\0';
    eipc_generate_request_id(h->request_id, sizeof(h->request_id));
    h->sequence = sequence;
    eipc_timestamp_now(h->timestamp, sizeof(h->timestamp));
    h->priority = EIPC_PRIORITY_P1;
    h->payload_format = EIPC_PAYLOAD_JSON;
}

static eipc_status_t build_and_send(eipc_client_t *c,
                                    uint8_t msg_type,
                                    const eipc_header_t *hdr,
                                    const uint8_t *payload,
                                    size_t payload_len) {
    eipc_frame_t frame;
    eipc_status_t rc;
    char header_json[EIPC_MAX_HEADER];
    size_t signable_len;

    memset(&frame, 0, sizeof(frame));

    frame.version = EIPC_PROTOCOL_VER;
    frame.msg_type = msg_type;
    frame.flags = EIPC_FLAG_HMAC;

        size_t hdr_json_len = 0;
    rc = eipc_header_to_json(hdr, header_json, sizeof(header_json), &hdr_json_len);
    if (rc != EIPC_OK) return rc;
    memcpy(frame.header, header_json, hdr_json_len);
    frame.header_len = (uint32_t)hdr_json_len;

    if (payload && payload_len > 0) {
        if (payload_len > sizeof(frame.payload))
            return EIPC_ERR_FRAME_TOO_LARGE;
        memcpy(frame.payload, payload, payload_len);
        frame.payload_len = (uint32_t)payload_len;
    }

    {
        uint8_t signable[EIPC_FRAME_BUF_SIZE];
        signable_len = eipc_frame_signable_bytes(&frame, signable, sizeof(signable));
        if (signable_len == 0)
            return EIPC_ERR_INTEGRITY;

        eipc_hmac_sign(c->hmac_key, c->hmac_key_len,
                       signable, signable_len,
                       frame.mac);
    }

    return eipc_transport_send_frame(c->sock, &frame);
}

/* --------------- public API --------------- */

eipc_status_t eipc_client_init(eipc_client_t *c, const char *service_id) {
    if (!c || !service_id) return EIPC_ERR_INVALID;

    memset(c, 0, sizeof(*c));
    c->sock = EIPC_INVALID_SOCKET;
    strncpy(c->service_id, service_id, sizeof(c->service_id) - 1);
    c->service_id[sizeof(c->service_id) - 1] = '\0';

    return EIPC_OK;
}

eipc_status_t eipc_client_connect(eipc_client_t *c,
                                  const char *address,
                                  const char *hmac_key) {
    eipc_status_t rc;
    size_t key_len;

    if (!c || !address || !hmac_key) return EIPC_ERR_INVALID;

    key_len = strlen(hmac_key);
    if (key_len > sizeof(c->hmac_key)) return EIPC_ERR_INVALID;
    memcpy(c->hmac_key, hmac_key, key_len);
    c->hmac_key_len = (uint32_t)key_len;

    rc = eipc_transport_connect(&c->sock, address);
    if (rc != EIPC_OK) return rc;

    c->connected = true;
    c->sequence = 0;

    return EIPC_OK;
}

eipc_status_t eipc_client_send_intent(eipc_client_t *c,
                                      const char *intent,
                                      float confidence) {
    eipc_header_t hdr;
    eipc_intent_event_t ev;
    char payload_json[EIPC_MAX_PAYLOAD];
    eipc_status_t rc;

    if (!c || !c->connected || !intent) return EIPC_ERR_INVALID;

    c->sequence++;

    fill_header(&hdr, c->service_id, c->sequence);

    memset(&ev, 0, sizeof(ev));
    strncpy(ev.intent, intent, sizeof(ev.intent) - 1);
    ev.intent[sizeof(ev.intent) - 1] = '\0';
    ev.confidence = confidence;

    size_t payload_written = 0;
    rc = eipc_intent_to_json(&ev, payload_json, sizeof(payload_json), &payload_written);
    if (rc != EIPC_OK) return rc;

    return build_and_send(c, EIPC_MSG_INTENT, &hdr,
                          (const uint8_t *)payload_json, strlen(payload_json));
}

eipc_status_t eipc_client_send_tool_request(eipc_client_t *c,
                                            const char *tool,
                                            const eipc_kv_t *args,
                                            int arg_count) {
    eipc_header_t hdr;
    eipc_tool_request_t req;
    char payload_json[EIPC_MAX_PAYLOAD];
    eipc_status_t rc;

    if (!c || !c->connected || !tool) return EIPC_ERR_INVALID;

    c->sequence++;

    fill_header(&hdr, c->service_id, c->sequence);

    memset(&req, 0, sizeof(req));
    strncpy(req.tool, tool, sizeof(req.tool) - 1);
    req.tool[sizeof(req.tool) - 1] = '\0';
    if (args && arg_count > 0) {
        int n = arg_count;
        if (n > EIPC_MAX_ARGS) n = EIPC_MAX_ARGS;
        memcpy(req.args, args, sizeof(eipc_kv_t) * (size_t)n);
        req.arg_count = n;
    }

    size_t payload_written = 0;
    rc = eipc_tool_request_to_json(&req, payload_json, sizeof(payload_json), &payload_written);
    if (rc != EIPC_OK) return rc;

    return build_and_send(c, EIPC_MSG_TOOL_REQUEST, &hdr,
                          (const uint8_t *)payload_json, strlen(payload_json));
}

eipc_status_t eipc_client_send_heartbeat(eipc_client_t *c) {
    eipc_header_t hdr;
    eipc_heartbeat_event_t hb;
    char payload_json[EIPC_MAX_PAYLOAD];
    eipc_status_t rc;

    if (!c || !c->connected) return EIPC_ERR_INVALID;

    c->sequence++;

    fill_header(&hdr, c->service_id, c->sequence);

    memset(&hb, 0, sizeof(hb));
    strncpy(hb.service, c->service_id, sizeof(hb.service) - 1);
    hb.service[sizeof(hb.service) - 1] = '\0';
    strncpy(hb.status, "alive", sizeof(hb.status) - 1);
    hb.status[sizeof(hb.status) - 1] = '\0';

    size_t payload_written = 0;
    rc = eipc_heartbeat_to_json(&hb, payload_json, sizeof(payload_json), &payload_written);
    if (rc != EIPC_OK) return rc;

    return build_and_send(c, EIPC_MSG_HEARTBEAT, &hdr,
                          (const uint8_t *)payload_json, strlen(payload_json));
}

eipc_status_t eipc_client_send_chat(eipc_client_t *c,
                                    const eipc_chat_request_t *req) {
    eipc_header_t hdr;
    char payload_json[EIPC_MAX_PAYLOAD];
    eipc_status_t rc;

    if (!c || !c->connected || !req) return EIPC_ERR_INVALID;

    c->sequence++;
    fill_header(&hdr, c->service_id, c->sequence);
    strncpy(hdr.capability, "ai:chat", sizeof(hdr.capability) - 1);
    hdr.capability[sizeof(hdr.capability) - 1] = '\0';

    size_t chat_written = 0;
    rc = eipc_chat_request_to_json(req, payload_json, sizeof(payload_json), &chat_written);
    if (rc != EIPC_OK) return rc;

    return build_and_send(c, EIPC_MSG_CHAT, &hdr,
                          (const uint8_t *)payload_json, strlen(payload_json));
}

eipc_status_t eipc_client_send_complete(eipc_client_t *c,
                                        const char *prompt,
                                        const char *session_id) {
    eipc_header_t hdr;
    char payload_json[EIPC_MAX_PAYLOAD];
    int n;

    char escaped_session[256];
    char escaped_prompt[EIPC_MAX_PAYLOAD];

    if (!c || !c->connected || !prompt) return EIPC_ERR_INVALID;

    c->sequence++;
    fill_header(&hdr, c->service_id, c->sequence);
    strncpy(hdr.capability, "ai:chat", sizeof(hdr.capability) - 1);
    hdr.capability[sizeof(hdr.capability) - 1] = '\0';

    eipc_json_escape(session_id ? session_id : "", escaped_session, sizeof(escaped_session));
    eipc_json_escape(prompt, escaped_prompt, sizeof(escaped_prompt));

    n = snprintf(payload_json, sizeof(payload_json),
        "{\"session_id\":\"%s\",\"prompt\":\"%s\",\"model\":\"\",\"max_tokens\":0}",
        escaped_session, escaped_prompt);
    if (n < 0 || (size_t)n >= sizeof(payload_json)) return EIPC_ERR_FRAME_TOO_LARGE;

    return build_and_send(c, EIPC_MSG_COMPLETE, &hdr,
                          (const uint8_t *)payload_json, (size_t)n);
}

eipc_status_t eipc_client_receive(eipc_client_t *c, eipc_message_t *msg) {
    eipc_frame_t frame;
    eipc_header_t hdr;
    eipc_status_t rc;

    if (!c || !c->connected || !msg) return EIPC_ERR_INVALID;

    memset(&frame, 0, sizeof(frame));

    rc = eipc_transport_recv_frame(c->sock, &frame);
    if (rc != EIPC_OK) return rc;

    /* Fail closed, mirroring the Go core (verifyFrameIntegrity): a keyed
     * endpoint must not let the sender decide whether authentication
     * happens by omitting EIPC_FLAG_HMAC. Reject unsigned frames before
     * parsing the header or payload. An empty key (hmac_key_len == 0)
     * keeps the previous behaviour, as in Go. */
    if (c->hmac_key_len > 0 && !(frame.flags & EIPC_FLAG_HMAC))
        return EIPC_ERR_AUTH;

    if (frame.flags & EIPC_FLAG_HMAC) {
        uint8_t signable[EIPC_FRAME_BUF_SIZE];
        size_t signable_len = eipc_frame_signable_bytes(&frame, signable, sizeof(signable));
        if (signable_len == 0)
            return EIPC_ERR_INTEGRITY;

        if (!eipc_hmac_verify(c->hmac_key, c->hmac_key_len,
                              signable, signable_len, frame.mac))
            return EIPC_ERR_AUTH;
    }

    memset(msg, 0, sizeof(*msg));
    msg->msg_type = frame.msg_type;
    msg->version = frame.version;

    rc = eipc_header_from_json((const char *)frame.header, frame.header_len, &hdr);
    if (rc != EIPC_OK) return rc;

    strncpy(msg->source, hdr.service_id, sizeof(msg->source) - 1);
    msg->source[sizeof(msg->source) - 1] = '\0';
    strncpy(msg->session_id, hdr.session_id, sizeof(msg->session_id) - 1);
    msg->session_id[sizeof(msg->session_id) - 1] = '\0';
    strncpy(msg->request_id, hdr.request_id, sizeof(msg->request_id) - 1);
    msg->request_id[sizeof(msg->request_id) - 1] = '\0';
    msg->priority = hdr.priority;
    strncpy(msg->capability, hdr.capability, sizeof(msg->capability) - 1);
    msg->capability[sizeof(msg->capability) - 1] = '\0';

    if (frame.payload_len > 0) {
        if (frame.payload_len > sizeof(msg->payload))
            return EIPC_ERR_FRAME_TOO_LARGE;
        memcpy(msg->payload, frame.payload, frame.payload_len);
        msg->payload_len = frame.payload_len;
    }

    return EIPC_OK;
}

void eipc_client_close(eipc_client_t *c) {
    if (!c) return;

    if (c->sock != EIPC_INVALID_SOCKET) {
        eipc_transport_close(c->sock);
        c->sock = EIPC_INVALID_SOCKET;
    }
    c->connected = false;
    c->sequence = 0;
}
