// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

/*
 * Pins eipc_hmac_sign() output across message lengths, including the
 * sizes around the old 64 KiB stack-buffer limit, and checks that the
 * internal incremental SHA-256 (src/eipc_sha256.h) gives the one-shot
 * digest however the input is split. Expected values were computed with
 * Python's hmac/hashlib modules.
 */

#include "eipc.h"
#include "eipc_sha256.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>

static int g_pass = 0;
static int g_fail = 0;

#define TEST(name) printf("  TEST  %s ...\n", name)
#define PASS(name) do { printf("  PASS  %s\n", name); g_pass++; } while(0)
#define FAIL(name, msg) do { printf("  FAIL  %s: %s\n", name, msg); g_fail++; } while(0)

static int matches_hex(const uint8_t d[32], const char *expected_hex) {
    char hex[65];
    int i;
    for (i = 0; i < 32; i++)
        snprintf(hex + i * 2, 3, "%02x", d[i]);
    if (strcmp(hex, expected_hex) != 0) {
        printf("    computed: %s\n    expected: %s\n", hex, expected_hex);
        return 0;
    }
    return 1;
}

/* data[i] = (i * 31 + 7) & 0xff, key "bench-key". 65536 is the largest
 * message the previous implementation hashed from its stack buffer;
 * 65537 and 70000 took its heap path. */
static void test_hmac_large_messages(void) {
    static const struct {
        size_t len;
        const char *mac;
    } cases[] = {
        { 65536, "06d8071b98f5f5992bec2d8495824957cfaa334bd2b65a98068878c1ddc7d3a7" },
        { 65537, "013d03b4ad0cb191b7c9d3141cd18add13ecee71a0fdd7ab80b26d2f4aae47d7" },
        { 70000, "83a08db1733919a0635bcc8ad51bfb61056b26ef978338c843c29839f2eef0f7" },
    };
    const char *name = "hmac_large_messages";
    const uint8_t key[] = "bench-key";
    uint8_t mac[EIPC_MAC_SIZE];
    uint8_t *data = (uint8_t *)malloc(70000);
    size_t i;

    TEST(name);
    if (!data) {
        FAIL(name, "malloc failed");
        return;
    }
    for (i = 0; i < 70000; i++)
        data[i] = (uint8_t)((i * 31 + 7) & 0xff);
    for (i = 0; i < sizeof(cases) / sizeof(cases[0]); i++) {
        eipc_hmac_sign(key, sizeof(key) - 1, data, cases[i].len, mac);
        if (!matches_hex(mac, cases[i].mac)) {
            printf("    length %u\n", (unsigned)cases[i].len);
            FAIL(name, "MAC mismatch");
            free(data);
            return;
        }
        if (!eipc_hmac_verify(key, sizeof(key) - 1, data, cases[i].len, mac)) {
            FAIL(name, "verify rejected the MAC it just produced");
            free(data);
            return;
        }
    }
    free(data);
    PASS(name);
}

/* SHA-256 over the 301 concatenated HMACs of pat[0..n), n = 0..300,
 * pat[i] = (i * 7 + 3) & 0xff, key "sweep-key". */
static void test_hmac_length_sweep(void) {
    const char *name = "hmac_length_sweep_0_300";
    const uint8_t key[] = "sweep-key";
    uint8_t pat[300];
    uint8_t digest[32];
    uint8_t *cat = (uint8_t *)malloc(301 * EIPC_MAC_SIZE);
    size_t n;

    TEST(name);
    if (!cat) {
        FAIL(name, "malloc failed");
        return;
    }
    for (n = 0; n < sizeof(pat); n++)
        pat[n] = (uint8_t)((n * 7 + 3) & 0xff);
    for (n = 0; n <= sizeof(pat); n++)
        eipc_hmac_sign(key, sizeof(key) - 1, pat, n, cat + n * EIPC_MAC_SIZE);
    eipc_sha256(cat, 301 * EIPC_MAC_SIZE, digest);
    free(cat);
    if (!matches_hex(digest,
            "31f0e2289e14499350e4a7a20ff7569c3e51a23e5cc152a6ea03dd19d8caa949")) {
        FAIL(name, "HMAC sweep mismatch");
        return;
    }
    PASS(name);
}

/* Feeding the same bytes through init/update/final in pieces of every
 * size 1..130 (so pieces straddle block boundaries at every offset) must
 * give the one-shot eipc_sha256() digest. */
static void test_sha256_incremental_matches_oneshot(void) {
    const char *name = "sha256_incremental_matches_oneshot";
    uint8_t msg[1000];
    uint8_t want[32], got[32];
    eipc_sha256_ctx ctx;
    size_t step, off, take;

    TEST(name);
    for (off = 0; off < sizeof(msg); off++)
        msg[off] = (uint8_t)((off * 13 + 5) & 0xff);
    eipc_sha256(msg, sizeof(msg), want);

    for (step = 1; step <= 130; step++) {
        eipc_sha256_init(&ctx);
        eipc_sha256_update(&ctx, msg, 0);
        for (off = 0; off < sizeof(msg); off += take) {
            take = sizeof(msg) - off < step ? sizeof(msg) - off : step;
            eipc_sha256_update(&ctx, msg + off, take);
        }
        eipc_sha256_final(&ctx, got);
        if (memcmp(got, want, 32) != 0) {
            printf("    step %u\n", (unsigned)step);
            FAIL(name, "incremental digest differs from one-shot");
            return;
        }
    }
    PASS(name);
}

int main(void) {
    printf("=== EIPC HMAC streaming Tests ===\n");

    test_hmac_large_messages();
    test_hmac_length_sweep();
    test_sha256_incremental_matches_oneshot();

    printf("\nResults: %d passed, %d failed\n", g_pass, g_fail);
    return g_fail > 0 ? 1 : 0;
}
