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

/* ---- Golden bytes for eipc_tool_request_to_json ----
 * Argument keys and values are escaped (" \ \n \r \t); tool and permission
 * are copied as they are; at most EIPC_MAX_TOOL_ARGS arguments are used. */
static int test_tool_request_json_golden(void) {
    static eipc_tool_request_t req;
    char json[2048];
    size_t written = 0;

    memset(&req, 0, sizeof(req));
    strcpy(req.tool, "fs.read");
    strcpy(req.permission, "fs:read");
    ASSERT(eipc_tool_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK, "no args");
    ASSERT(strcmp(json, "{\"tool\":\"fs.read\",\"args\":{},\"permission\":\"fs:read\"}") == 0,
           "no args bytes");
    ASSERT(written == strlen(json), "no args length");

    req.arg_count = -3;
    ASSERT(eipc_tool_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK, "negative count");
    ASSERT(strcmp(json, "{\"tool\":\"fs.read\",\"args\":{},\"permission\":\"fs:read\"}") == 0,
           "negative count bytes");

    strcpy(req.tool, "t\"x\\");
    strcpy(req.permission, "p\n\xc3\xa9");
    strcpy(req.args[0].key, "pa\"th");
    strcpy(req.args[0].value, "C:\\tmp\\a b\n\r\t\x01\xe2\x82\xac");
    strcpy(req.args[1].key, "");
    strcpy(req.args[1].value, "");
    strcpy(req.args[2].key, "mode");
    strcpy(req.args[2].value, "r");
    req.arg_count = 3;
    ASSERT(eipc_tool_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK, "escaped args");
    ASSERT(strcmp(json, "{\"tool\":\"t\"x\\\",\"args\":{"
                        "\"pa\\\"th\":\"C:\\\\tmp\\\\a b\\n\\r\\t\x01\xe2\x82\xac\","
                        "\"\":\"\",\"mode\":\"r\"},"
                        "\"permission\":\"p\n\xc3\xa9\"}") == 0,
           "escaped args bytes, tool and permission raw");
    ASSERT(written == strlen(json), "escaped args length");
    return 0;
}

/* arg_count above EIPC_MAX_TOOL_ARGS uses the first EIPC_MAX_TOOL_ARGS. */
static int test_tool_request_json_max_args(void) {
    static eipc_tool_request_t req;
    static char json[8192], want[8192];
    size_t written = 0, pos = 0;
    int i;

    memset(&req, 0, sizeof(req));
    strcpy(req.tool, "t");
    for (i = 0; i < EIPC_MAX_TOOL_ARGS; i++) {
        snprintf(req.args[i].key, sizeof(req.args[i].key), "key%02d", i);
        snprintf(req.args[i].value, sizeof(req.args[i].value), "v\"%d", i);
    }
    req.arg_count = EIPC_MAX_TOOL_ARGS + 5;
    pos += (size_t)sprintf(want + pos, "{\"tool\":\"t\",\"args\":{");
    for (i = 0; i < EIPC_MAX_TOOL_ARGS; i++)
        pos += (size_t)sprintf(want + pos, "%s\"key%02d\":\"v\\\"%d\"", i ? "," : "", i, i);
    pos += (size_t)sprintf(want + pos, "},\"permission\":\"\"}");
    ASSERT(eipc_tool_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK, "16 args");
    ASSERT(written == pos && strcmp(json, want) == 0, "16 args bytes");
    return 0;
}

/* Output buffer boundary: buf_size == len + 1 fits; buf_size == len is
 * EIPC_ERR_BUFFER with *written untouched and buf cut to buf_size - 1
 * bytes plus a NUL (as snprintf leaves it); buf_size 0 is not written.
 * Arguments longer than the internal args limit are EIPC_ERR_BUFFER
 * before buf is touched, however large buf is. */
static int test_tool_request_json_buffer_boundary(void) {
    static eipc_tool_request_t req;
    static char full[8192], json[8192];
    size_t len, written;
    int i;

    memset(&req, 0, sizeof(req));
    strcpy(req.tool, "net.get");
    strcpy(req.permission, "net");
    strcpy(req.args[0].key, "url");
    strcpy(req.args[0].value, "http://x/\"q\"");
    req.arg_count = 1;
    ASSERT(eipc_tool_request_to_json(&req, full, sizeof(full), &written) == EIPC_OK, "reference");
    len = written;

    memset(json, 'x', sizeof(json));
    ASSERT(eipc_tool_request_to_json(&req, json, len + 1, &written) == EIPC_OK, "exactly fits");
    ASSERT(written == len && memcmp(json, full, len + 1) == 0, "exact-fit bytes");

    memset(json, 'x', sizeof(json));
    written = 12345;
    ASSERT(eipc_tool_request_to_json(&req, json, len, &written) == EIPC_ERR_BUFFER, "one byte short");
    ASSERT(written == 12345, "written untouched");
    ASSERT(memcmp(json, full, len - 1) == 0 && json[len - 1] == '\0' && json[len] == 'x',
           "cut like snprintf");

    memset(json, 'x', sizeof(json));
    ASSERT(eipc_tool_request_to_json(&req, json, 0, &written) == EIPC_ERR_BUFFER, "zero size");
    ASSERT(json[0] == 'x', "zero size not written");

    /* 8 args of 255 escaped-to-two-byte characters: far over the limit. */
    for (i = 0; i < 8; i++) {
        snprintf(req.args[i].key, sizeof(req.args[i].key), "k%d", i);
        memset(req.args[i].value, '"', sizeof(req.args[i].value) - 1);
    }
    req.arg_count = 8;
    memset(json, 'x', sizeof(json));
    written = 12345;
    ASSERT(eipc_tool_request_to_json(&req, json, sizeof(json), &written) == EIPC_ERR_BUFFER,
           "args over the limit");
    ASSERT(written == 12345 && json[0] == 'x', "args error leaves buf untouched");

    /* At the args limit: "{" + 8 x "\"kN\":\"v...\"" + 7 commas is 64 bytes
     * plus the values. With seven 255-byte values, a last value of 197
     * bytes ends the arguments at 2046 bytes and fits; 199 bytes would end
     * them at 2048 and is rejected. (198, ending at 2047, is the case
     * fixed separately for the args buffer overrun.) */
    for (i = 0; i < 8; i++)
        memset(req.args[i].value, 'v', 255);
    memset(req.args[7].value + 197, 0, sizeof(req.args[7].value) - 197);
    ASSERT(eipc_tool_request_to_json(&req, json, sizeof(json), &written) == EIPC_OK,
           "arguments of 2046 bytes fit");
    ASSERT(written == strlen(json) && strstr(json, "},\"permission\":\"net\"}") != NULL,
           "arguments of 2046 bytes encoded");
    memset(req.args[7].value, 'v', 199);
    written = 12345;
    ASSERT(eipc_tool_request_to_json(&req, json, sizeof(json), &written) == EIPC_ERR_BUFFER,
           "arguments of 2048 bytes rejected");
    ASSERT(written == 12345, "written untouched on args error");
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
    RUN(test_tool_request_json_golden);
    RUN(test_tool_request_json_max_args);
    RUN(test_tool_request_json_buffer_boundary);
    printf("\n%d/%d passed, %d failed\n",p,t,f);
    return f>0?1:0;
}
