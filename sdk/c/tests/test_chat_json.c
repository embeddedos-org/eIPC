// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

#include "eipc.h"
#include <stdio.h>
#include <string.h>

#define ASSERT(c,m) do{if(!(c)){printf("  FAIL: %s\n",m);return 1;}}while(0)
#define RUN(fn) do{printf("  %s ... ",#fn);if(fn()==0){printf("PASS\n");p++;}else f++;t++;}while(0)

static int test_chat_request_json_roundtrip(void) {
    eipc_chat_request_t req;
    memset(&req, 0, sizeof(req));
    strncpy(req.session_id, "sess-123", sizeof(req.session_id) - 1);
    strncpy(req.user_prompt, "hello world", sizeof(req.user_prompt) - 1);
    strncpy(req.model, "llama3", sizeof(req.model) - 1);
    req.max_tokens = 512;

    char json[4096];
    size_t written = 0;
    ASSERT(eipc_chat_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK,
           "serialize");
    ASSERT(written == strlen(json), "written matches the serialized length");

    eipc_chat_request_t parsed;
    ASSERT(eipc_chat_request_from_json(json, strlen(json), &parsed) == EIPC_OK, "deserialize");

    ASSERT(strcmp(parsed.session_id, "sess-123") == 0, "session_id");
    ASSERT(strcmp(parsed.user_prompt, "hello world") == 0, "user_prompt");
    ASSERT(strcmp(parsed.model, "llama3") == 0, "model");
    ASSERT(parsed.max_tokens == 512, "max_tokens");
    return 0;
}

static int test_chat_response_json_roundtrip(void) {
    eipc_chat_response_t resp;
    memset(&resp, 0, sizeof(resp));
    strncpy(resp.session_id, "sess-456", sizeof(resp.session_id) - 1);
    strncpy(resp.response, "AI says hi", sizeof(resp.response) - 1);
    strncpy(resp.model, "gpt4", sizeof(resp.model) - 1);
    resp.tokens_used = 42;

    char json[4096];
    size_t written = 0;
    ASSERT(eipc_chat_response_to_json(&resp, json, sizeof(json), &written) == EIPC_OK,
           "serialize");
    ASSERT(written == strlen(json), "written matches the serialized length");

    eipc_chat_response_t parsed;
    ASSERT(eipc_chat_response_from_json(json, strlen(json), &parsed) == EIPC_OK, "deserialize");

    ASSERT(strcmp(parsed.session_id, "sess-456") == 0, "session_id");
    ASSERT(strcmp(parsed.response, "AI says hi") == 0, "response");
    ASSERT(strcmp(parsed.model, "gpt4") == 0, "model");
    ASSERT(parsed.tokens_used == 42, "tokens_used");
    return 0;
}

static int test_chat_null_args(void) {
    char buf[256];
    size_t written = 0;
    eipc_chat_request_t req;
    eipc_chat_response_t resp;

    memset(&req, 0, sizeof(req));
    memset(&resp, 0, sizeof(resp));

    ASSERT(eipc_chat_request_to_json(NULL, buf, sizeof(buf), &written) == EIPC_ERR_INVALID,
           "null req");
    ASSERT(eipc_chat_response_to_json(NULL, buf, sizeof(buf), &written) == EIPC_ERR_INVALID,
           "null resp");
    ASSERT(eipc_chat_request_from_json(NULL, 0, NULL) == EIPC_ERR_INVALID, "null json");

    /* The out-parameter is mandatory: the implementation dereferences it. */
    ASSERT(eipc_chat_request_to_json(&req, buf, sizeof(buf), NULL) == EIPC_ERR_INVALID,
           "null written rejected for request");
    ASSERT(eipc_chat_response_to_json(&resp, buf, sizeof(buf), NULL) == EIPC_ERR_INVALID,
           "null written rejected for response");
    ASSERT(eipc_chat_request_to_json(&req, NULL, sizeof(buf), &written) == EIPC_ERR_INVALID,
           "null buffer rejected");

    /* A buffer too small must be reported, not truncated silently. */
    ASSERT(eipc_chat_request_to_json(&req, buf, 4, &written) == EIPC_ERR_FRAME_TOO_LARGE,
           "undersized buffer reported");
    return 0;
}

/* The *_from_json decoders must undo JSON string escapes. They used to copy
 * the bytes between the quotes verbatim, so a value written by
 * eipc_ack_to_json() or eipc_intent_to_json() came back with its
 * backslashes, and text from Go's encoding/json, which writes <, > and &
 * as \u003c, \u003e and \u0026, came back as those six-character codes. */
static int test_json_string_escapes_decoded(void) {
    eipc_ack_t ack, ack_parsed;
    eipc_intent_t intent, intent_parsed;
    eipc_chat_response_t resp;
    char json[1024];
    size_t written = 0;

    memset(&ack, 0, sizeof(ack));
    strncpy(ack.request_id, "req-1", sizeof(ack.request_id) - 1);
    strncpy(ack.status, "failed", sizeof(ack.status) - 1);
    strncpy(ack.error, "open \"C:\\tmp\"\nfailed\tagain", sizeof(ack.error) - 1);
    ASSERT(eipc_ack_to_json(&ack, json, sizeof(json), &written) == EIPC_OK, "ack serialize");
    ASSERT(eipc_ack_from_json(json, strlen(json), &ack_parsed) == EIPC_OK, "ack deserialize");
    ASSERT(strcmp(ack_parsed.error, ack.error) == 0, "ack error round-trips");

    memset(&intent, 0, sizeof(intent));
    strncpy(intent.intent, "say \"hi\"", sizeof(intent.intent) - 1);
    strncpy(intent.session_id, "sess-9", sizeof(intent.session_id) - 1);
    intent.confidence = 0.5f;
    ASSERT(eipc_intent_to_json(&intent, json, sizeof(json), &written) == EIPC_OK,
           "intent serialize");
    ASSERT(eipc_intent_from_json(json, strlen(json), &intent_parsed) == EIPC_OK,
           "intent deserialize");
    ASSERT(strcmp(intent_parsed.intent, "say \"hi\"") == 0, "intent round-trips");

    /* Go's json.Marshal writes < and & as \u003c and \u0026; \/, a
     * \u00e9 and a surrogate pair are valid JSON from any encoder. */
    const char *from_go =
        "{\"session_id\":\"s-1\","
        "\"response\":\"a \\u003c b \\u0026 c \\u00e9 \\/ \\ud83d\\ude00\","
        "\"model\":\"m\",\"tokens_used\":3}";
    ASSERT(eipc_chat_response_from_json(from_go, strlen(from_go), &resp) == EIPC_OK,
           "go response deserialize");
    ASSERT(strcmp(resp.response, "a < b & c \xc3\xa9 / \xf0\x9f\x98\x80") == 0,
           "\\u escapes decoded to UTF-8");
    ASSERT(resp.tokens_used == 3, "tokens_used after escaped string");

    /* A NUL would cut the C string short; \u0000 decodes to U+FFFD. */
    const char *with_nul = "{\"intent\":\"a\\u0000b\",\"confidence\":1}";
    ASSERT(eipc_intent_from_json(with_nul, strlen(with_nul), &intent_parsed) == EIPC_OK,
           "intent with \\u0000 deserialize");
    ASSERT(strcmp(intent_parsed.intent, "a\xEF\xBF\xBD" "b") == 0, "\\u0000 decoded to U+FFFD");
    return 0;
}

/* A key is a quoted name followed by a colon. The lookup used strstr() on
 * "error" alone, so it found the status value "error" first and returned
 * an empty error message for every ack that reported a failure. */
static int test_json_key_not_matched_in_value(void) {
    eipc_ack_t ack, parsed;
    eipc_header_t hdr;
    char json[512];
    size_t written = 0;

    memset(&ack, 0, sizeof(ack));
    strncpy(ack.request_id, "req-2", sizeof(ack.request_id) - 1);
    strncpy(ack.status, "error", sizeof(ack.status) - 1);
    strncpy(ack.error, "disk full", sizeof(ack.error) - 1);
    ASSERT(eipc_ack_to_json(&ack, json, sizeof(json), &written) == EIPC_OK, "ack serialize");
    ASSERT(eipc_ack_from_json(json, strlen(json), &parsed) == EIPC_OK, "ack deserialize");
    ASSERT(strcmp(parsed.status, "error") == 0, "status");
    ASSERT(strcmp(parsed.error, "disk full") == 0, "error message after an \"error\" status");

    const char *h = "{\"service_id\":\"priority\",\"priority\":2}";
    ASSERT(eipc_header_from_json(h, strlen(h), &hdr) == EIPC_OK, "header deserialize");
    ASSERT(hdr.priority == 2, "number after a string value equal to its key");
    return 0;
}

/* ---- Golden bytes for the chat encoders ----
 * These pin the exact output of eipc_chat_request_to_json() and
 * eipc_chat_response_to_json(): which bytes are escaped (only " \ \n \r
 * \t), which pass through raw (other control bytes, UTF-8), how %d prints
 * the integer, and what an undersized buffer gets. */

/* Append n copies of s to dst at *pos (test helper for long expectations). */
static void put_rep(char *dst, size_t *pos, const char *s, size_t n) {
    size_t i, len = strlen(s);
    for (i = 0; i < n; i++) {
        memcpy(dst + *pos, s, len);
        *pos += len;
    }
    dst[*pos] = '\0';
}

static int test_chat_request_json_golden(void) {
    eipc_chat_request_t req;
    char json[512];
    size_t written = 0;

    memset(&req, 0, sizeof(req));
    strcpy(req.session_id, "s\"1");
    strcpy(req.user_prompt, "a\"b\\c\nd\re\tf/g");
    strcpy(req.model, "m\\x");
    req.max_tokens = -7;
    ASSERT(eipc_chat_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK,
           "escapes serialize");
    ASSERT(strcmp(json, "{\"session_id\":\"s\\\"1\","
                        "\"user_prompt\":\"a\\\"b\\\\c\\nd\\re\\tf/g\","
                        "\"model\":\"m\\\\x\",\"max_tokens\":-7}") == 0,
           "escaped request bytes");
    ASSERT(written == strlen(json), "escaped request length");

    /* UTF-8 and the other control bytes are copied through unescaped. */
    memset(&req, 0, sizeof(req));
    strcpy(req.user_prompt, "caf\xc3\xa9 \xf0\x9f\x98\x80 \x01\x1f\b\f\x7f");
    strcpy(req.model, "\xe2\x82\xac");
    req.max_tokens = 2147483647;
    ASSERT(eipc_chat_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK,
           "raw bytes serialize");
    ASSERT(strcmp(json, "{\"session_id\":\"\","
                        "\"user_prompt\":\"caf\xc3\xa9 \xf0\x9f\x98\x80 \x01\x1f\b\f\x7f\","
                        "\"model\":\"\xe2\x82\xac\",\"max_tokens\":2147483647}") == 0,
           "raw request bytes");
    ASSERT(written == strlen(json), "raw request length");
    return 0;
}

static int test_chat_response_json_golden(void) {
    eipc_chat_response_t resp;
    char json[512];
    size_t written = 0;

    memset(&resp, 0, sizeof(resp));
    strcpy(resp.session_id, "\t\"");
    strcpy(resp.response, "line1\r\nline2 \\ \xc3\xa9 \x02");
    strcpy(resp.model, "gpt\"4");
    resp.tokens_used = -2147483647 - 1;
    ASSERT(eipc_chat_response_to_json(&resp, json, sizeof(json), &written) == EIPC_OK,
           "response serialize");
    ASSERT(strcmp(json, "{\"session_id\":\"\\t\\\"\","
                        "\"response\":\"line1\\r\\nline2 \\\\ \xc3\xa9 \x02\","
                        "\"model\":\"gpt\\\"4\",\"tokens_used\":-2147483648}") == 0,
           "escaped response bytes");
    ASSERT(written == strlen(json), "escaped response length");

    memset(&resp, 0, sizeof(resp));
    ASSERT(eipc_chat_response_to_json(&resp, json, sizeof(json), &written) == EIPC_OK,
           "empty response serialize");
    ASSERT(strcmp(json, "{\"session_id\":\"\",\"response\":\"\","
                        "\"model\":\"\",\"tokens_used\":0}") == 0,
           "empty response bytes");
    ASSERT(written == strlen(json), "empty response length");
    return 0;
}

/* Every field at its maximum length, made of characters that escape to two
 * bytes: the output is over twice EIPC_MAX_PAYLOAD and must still be exact. */
static int test_chat_json_max_length_fields(void) {
    static eipc_chat_request_t req;
    static eipc_chat_response_t resp;
    static char json[3 * EIPC_MAX_PAYLOAD];
    static char want[3 * EIPC_MAX_PAYLOAD];
    size_t written = 0, pos = 0;

    memset(&req, 0, sizeof(req));
    memset(req.session_id, '"', sizeof(req.session_id) - 1);
    memset(req.user_prompt, '\\', sizeof(req.user_prompt) - 1);
    memset(req.model, '\n', sizeof(req.model) - 1);
    req.max_tokens = 4096;
    put_rep(want, &pos, "{\"session_id\":\"", 1);
    put_rep(want, &pos, "\\\"", sizeof(req.session_id) - 1);
    put_rep(want, &pos, "\",\"user_prompt\":\"", 1);
    put_rep(want, &pos, "\\\\", sizeof(req.user_prompt) - 1);
    put_rep(want, &pos, "\",\"model\":\"", 1);
    put_rep(want, &pos, "\\n", sizeof(req.model) - 1);
    put_rep(want, &pos, "\",\"max_tokens\":4096}", 1);
    ASSERT(eipc_chat_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK,
           "max request serialize");
    ASSERT(written == pos && strcmp(json, want) == 0, "max request bytes");

    pos = 0;
    memset(&resp, 0, sizeof(resp));
    memset(resp.session_id, '\r', sizeof(resp.session_id) - 1);
    memset(resp.response, '\t', sizeof(resp.response) - 1);
    memset(resp.model, '"', sizeof(resp.model) - 1);
    resp.tokens_used = 1;
    put_rep(want, &pos, "{\"session_id\":\"", 1);
    put_rep(want, &pos, "\\r", sizeof(resp.session_id) - 1);
    put_rep(want, &pos, "\",\"response\":\"", 1);
    put_rep(want, &pos, "\\t", sizeof(resp.response) - 1);
    put_rep(want, &pos, "\",\"model\":\"", 1);
    put_rep(want, &pos, "\\\"", sizeof(resp.model) - 1);
    put_rep(want, &pos, "\",\"tokens_used\":1}", 1);
    ASSERT(eipc_chat_response_to_json(&resp, json, sizeof(json), &written) == EIPC_OK,
           "max response serialize");
    ASSERT(written == pos && strcmp(json, want) == 0, "max response bytes");
    return 0;
}

/* A buffer one byte larger than the output (room for the NUL) fits; one
 * byte smaller is EIPC_ERR_FRAME_TOO_LARGE, *written is left alone, and the
 * buffer holds the output cut to buf_size - 1 bytes plus a NUL, as
 * snprintf() leaves it. A zero-size buffer is not written at all. */
static int test_chat_json_buffer_boundary(void) {
    eipc_chat_request_t req;
    eipc_chat_response_t resp;
    char full[256], json[256];
    size_t len, written, cut;

    memset(&req, 0, sizeof(req));
    strcpy(req.session_id, "sess");
    strcpy(req.user_prompt, "say \"hi\"\n");
    strcpy(req.model, "m");
    req.max_tokens = 12;
    ASSERT(eipc_chat_request_to_json(&req, full, sizeof(full), &written) == EIPC_OK,
           "reference request");
    len = written;

    memset(json, 'x', sizeof(json));
    written = 0;
    ASSERT(eipc_chat_request_to_json(&req, json, len + 1, &written) == EIPC_OK,
           "request exactly fits");
    ASSERT(written == len && memcmp(json, full, len + 1) == 0, "request exact-fit bytes");

    memset(json, 'x', sizeof(json));
    written = 12345;
    ASSERT(eipc_chat_request_to_json(&req, json, len, &written) == EIPC_ERR_FRAME_TOO_LARGE,
           "request one byte short");
    ASSERT(written == 12345, "written untouched on error");
    ASSERT(memcmp(json, full, len - 1) == 0 && json[len - 1] == '\0' && json[len] == 'x',
           "request truncated like snprintf");

    /* Cut inside a two-byte escape: the backslash is kept, as snprintf does. */
    cut = (size_t)(strchr(full, '\\') - full) + 2;
    memset(json, 'x', sizeof(json));
    ASSERT(eipc_chat_request_to_json(&req, json, cut, &written) == EIPC_ERR_FRAME_TOO_LARGE,
           "request cut inside an escape");
    ASSERT(memcmp(json, full, cut - 1) == 0 && json[cut - 2] == '\\' && json[cut - 1] == '\0',
           "request cut inside an escape bytes");

    memset(json, 'x', sizeof(json));
    ASSERT(eipc_chat_request_to_json(&req, json, 0, &written) == EIPC_ERR_FRAME_TOO_LARGE,
           "request zero-size buffer");
    ASSERT(json[0] == 'x', "zero-size buffer not written");

    memset(json, 'x', sizeof(json));
    ASSERT(eipc_chat_request_to_json(&req, json, 1, &written) == EIPC_ERR_FRAME_TOO_LARGE,
           "request one-byte buffer");
    ASSERT(json[0] == '\0' && json[1] == 'x', "one-byte buffer holds only the NUL");

    memset(&resp, 0, sizeof(resp));
    strcpy(resp.session_id, "sess");
    strcpy(resp.response, "tab\there");
    strcpy(resp.model, "m");
    resp.tokens_used = -1;
    ASSERT(eipc_chat_response_to_json(&resp, full, sizeof(full), &written) == EIPC_OK,
           "reference response");
    len = written;

    memset(json, 'x', sizeof(json));
    ASSERT(eipc_chat_response_to_json(&resp, json, len + 1, &written) == EIPC_OK,
           "response exactly fits");
    ASSERT(written == len && memcmp(json, full, len + 1) == 0, "response exact-fit bytes");

    memset(json, 'x', sizeof(json));
    written = 12345;
    ASSERT(eipc_chat_response_to_json(&resp, json, len, &written) == EIPC_ERR_FRAME_TOO_LARGE,
           "response one byte short");
    ASSERT(written == 12345, "written untouched on error");
    ASSERT(memcmp(json, full, len - 1) == 0 && json[len - 1] == '\0' && json[len] == 'x',
           "response truncated like snprintf");

    memset(json, 'x', sizeof(json));
    ASSERT(eipc_chat_response_to_json(&resp, json, 0, &written) == EIPC_ERR_FRAME_TOO_LARGE,
           "response zero-size buffer");
    ASSERT(json[0] == 'x', "zero-size buffer not written");
    return 0;
}

int main(void) {
    int p=0,f=0,t=0;
    printf("=== EIPC Chat JSON Tests ===\n\n");
    RUN(test_chat_request_json_roundtrip);
    RUN(test_chat_response_json_roundtrip);
    RUN(test_chat_null_args);
    RUN(test_json_key_not_matched_in_value);
    RUN(test_json_string_escapes_decoded);
    RUN(test_chat_request_json_golden);
    RUN(test_chat_response_json_golden);
    RUN(test_chat_json_max_length_fields);
    RUN(test_chat_json_buffer_boundary);
    printf("\n%d/%d passed, %d failed\n",p,t,f);
    return f>0?1:0;
}
