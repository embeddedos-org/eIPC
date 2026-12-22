// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

/*
 * SHA-256 known-answer tests for the SDK's internal eipc_sha256()
 * (src/eipc_sha256.h, not public API). Vectors are FIPS 180-4 / NIST
 * CSRC examples; the length sweep pins every input length 0..300, which
 * covers the 55/56/63/64/65-byte padding and block boundaries.
 */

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

static void to_hex(const uint8_t d[32], char out[65]) {
    int i;
    for (i = 0; i < 32; i++)
        snprintf(out + i * 2, 3, "%02x", d[i]);
}

static void check_digest(const char *name, const uint8_t *data, size_t len,
                         const char *expected_hex) {
    uint8_t d[32];
    char hex[65];

    TEST(name);
    eipc_sha256(data, len, d);
    to_hex(d, hex);
    if (strcmp(hex, expected_hex) != 0) {
        printf("    computed: %s\n    expected: %s\n", hex, expected_hex);
        FAIL(name, "digest mismatch");
        return;
    }
    PASS(name);
}

static void test_fips_vectors(void) {
    const char *msg448 =
        "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq";
    const char *msg896 =
        "abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmn"
        "hijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrstnopqrstu";

    check_digest("sha256_empty", (const uint8_t *)"", 0,
        "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855");
    check_digest("sha256_abc", (const uint8_t *)"abc", 3,
        "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
    check_digest("sha256_448bit", (const uint8_t *)msg448, strlen(msg448),
        "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1");
    check_digest("sha256_896bit", (const uint8_t *)msg896, strlen(msg896),
        "cf5b16a778af8380036ce59e7b0492370b249b11e8f07a51afac45037afee9d1");
}

static void test_million_a(void) {
    const size_t n = 1000000;
    uint8_t *buf = (uint8_t *)malloc(n);

    if (!buf) {
        TEST("sha256_million_a");
        FAIL("sha256_million_a", "malloc failed");
        return;
    }
    memset(buf, 'a', n);
    check_digest("sha256_million_a", buf, n,
        "cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0");
    free(buf);
}

/* SHA-256 of the 301 concatenated digests of pat[0..n), n = 0..300, with
 * pat[i] = (i * 7 + 3) & 0xff. Expected value computed with Python's
 * hashlib. */
static void test_length_sweep(void) {
    uint8_t pat[300];
    uint8_t *cat = (uint8_t *)malloc(301 * 32);
    size_t n;

    if (!cat) {
        TEST("sha256_length_sweep_0_300");
        FAIL("sha256_length_sweep_0_300", "malloc failed");
        return;
    }
    for (n = 0; n < sizeof(pat); n++)
        pat[n] = (uint8_t)((n * 7 + 3) & 0xff);
    for (n = 0; n <= sizeof(pat); n++)
        eipc_sha256(pat, n, cat + n * 32);
    check_digest("sha256_length_sweep_0_300", cat, 301 * 32,
        "7d917fbd2cf49ddff9ad0a8706bba32d204e92e71d2e369c5a03d6af29278c9f");
    free(cat);
}

int main(void) {
    printf("=== EIPC SHA-256 Tests ===\n");

    test_fips_vectors();
    test_million_a();
    test_length_sweep();

    printf("\nResults: %d passed, %d failed\n", g_pass, g_fail);
    return g_fail > 0 ? 1 : 0;
}
