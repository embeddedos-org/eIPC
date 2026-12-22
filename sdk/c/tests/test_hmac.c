// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

#include "eipc.h"
#include <stdio.h>
#include <string.h>
#include <stdint.h>

static int g_pass = 0;
static int g_fail = 0;

#define TEST(name) printf("  TEST  %s ...\n", name)
#define PASS(name) do { printf("  PASS  %s\n", name); g_pass++; } while(0)
#define FAIL(name, msg) do { printf("  FAIL  %s: %s\n", name, msg); g_fail++; } while(0)

static void test_hmac_sign_verify(void) {
    const char *name = "hmac_sign_verify";
    TEST(name);

    const uint8_t key[] = "my-secret-key-for-testing-12345";
    const uint8_t data[] = "hello eipc world";
    uint8_t mac[EIPC_MAC_SIZE];

    eipc_hmac_sign(key, sizeof(key) - 1, data, sizeof(data) - 1, mac);

    int valid = eipc_hmac_verify(key, sizeof(key) - 1, data, sizeof(data) - 1, mac);
    if (!valid) {
        FAIL(name, "verify returned false for valid signature");
        return;
    }

    PASS(name);
}

static void test_hmac_tampered_data(void) {
    const char *name = "hmac_tampered_data";
    TEST(name);

    const uint8_t key[] = "my-secret-key-for-testing-12345";
    uint8_t data[] = "hello eipc world";
    uint8_t mac[EIPC_MAC_SIZE];

    eipc_hmac_sign(key, sizeof(key) - 1, data, sizeof(data) - 1, mac);

    data[0] ^= 0x01;

    int valid = eipc_hmac_verify(key, sizeof(key) - 1, data, sizeof(data) - 1, mac);
    if (valid) {
        FAIL(name, "verify returned true for tampered data");
        return;
    }

    PASS(name);
}

static void test_hmac_wrong_key(void) {
    const char *name = "hmac_wrong_key";
    TEST(name);

    const uint8_t key_a[] = "key-alpha-secret-1234567890abc";
    const uint8_t key_b[] = "key-bravo-secret-0987654321xyz";
    const uint8_t data[] = "message to authenticate";
    uint8_t mac[EIPC_MAC_SIZE];

    eipc_hmac_sign(key_a, sizeof(key_a) - 1, data, sizeof(data) - 1, mac);

    int valid = eipc_hmac_verify(key_b, sizeof(key_b) - 1, data, sizeof(data) - 1, mac);
    if (valid) {
        FAIL(name, "verify returned true with wrong key");
        return;
    }

    PASS(name);
}

static void test_hmac_known_vector(void) {
    const char *name = "hmac_known_vector";
    TEST(name);

    /* RFC 4231 Test Case 2:
     *   Key  = "Jefe"
     *   Data = "what do ya want for nothing?"
     *   HMAC-SHA256 = 5bdcc146bf60754e6a042426089575c7
     *                 5a003f089d2739839dec58b964ec3843
     */
    const uint8_t key[] = "Jefe";
    const uint8_t data[] = "what do ya want for nothing?";
    const uint8_t expected[32] = {
        0x5b, 0xdc, 0xc1, 0x46, 0xbf, 0x60, 0x75, 0x4e,
        0x6a, 0x04, 0x24, 0x26, 0x08, 0x95, 0x75, 0xc7,
        0x5a, 0x00, 0x3f, 0x08, 0x9d, 0x27, 0x39, 0x83,
        0x9d, 0xec, 0x58, 0xb9, 0x64, 0xec, 0x38, 0x43
    };
    uint8_t mac[EIPC_MAC_SIZE];

    eipc_hmac_sign(key, 4, data, 28, mac);

    if (memcmp(mac, expected, 32) != 0) {
        printf("    computed: ");
        for (int i = 0; i < 32; i++) printf("%02x", mac[i]);
        printf("\n    expected: ");
        for (int i = 0; i < 32; i++) printf("%02x", expected[i]);
        printf("\n");
        FAIL(name, "MAC does not match RFC 4231 test vector");
        return;
    }

    PASS(name);
}

static void check_hmac(const char *name,
                       const uint8_t *key, size_t key_len,
                       const uint8_t *data, size_t data_len,
                       const char *expected_hex) {
    uint8_t mac[EIPC_MAC_SIZE];
    char hex[2 * EIPC_MAC_SIZE + 1];
    int i;

    TEST(name);
    eipc_hmac_sign(key, key_len, data, data_len, mac);
    for (i = 0; i < EIPC_MAC_SIZE; i++)
        snprintf(hex + i * 2, 3, "%02x", mac[i]);
    if (strcmp(hex, expected_hex) != 0) {
        printf("    computed: %s\n    expected: %s\n", hex, expected_hex);
        FAIL(name, "MAC does not match RFC 4231 test vector");
        return;
    }
    if (!eipc_hmac_verify(key, key_len, data, data_len, mac)) {
        FAIL(name, "verify returned false for the RFC 4231 MAC");
        return;
    }
    PASS(name);
}

/* RFC 4231 test cases 1, 3, 4, 6 and 7 (HMAC-SHA256). Case 2 is
 * test_hmac_known_vector above; case 5 is a truncated MAC, which this
 * API does not produce. Cases 6 and 7 use a 131-byte key (hashed first)
 * and case 7 has multi-block data. */
static void test_hmac_rfc4231(void) {
    uint8_t key[131];
    uint8_t data[50];
    size_t i;
    const char *tc6 = "Test Using Larger Than Block-Size Key - Hash Key First";
    const char *tc7 =
        "This is a test using a larger than block-size key and a larger "
        "than block-size data. The key needs to be hashed before being "
        "used by the HMAC algorithm.";

    memset(key, 0x0b, 20);
    check_hmac("hmac_rfc4231_tc1", key, 20, (const uint8_t *)"Hi There", 8,
        "b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7");

    memset(key, 0xaa, 20);
    memset(data, 0xdd, 50);
    check_hmac("hmac_rfc4231_tc3", key, 20, data, 50,
        "773ea91e36800e46854db8ebd09181a72959098b3ef8c122d9635514ced565fe");

    for (i = 0; i < 25; i++)
        key[i] = (uint8_t)(i + 1);
    memset(data, 0xcd, 50);
    check_hmac("hmac_rfc4231_tc4", key, 25, data, 50,
        "82558a389a443c0ea4cc819899f2083a85f0faa3e578f8077a2e3ff46729665b");

    memset(key, 0xaa, 131);
    check_hmac("hmac_rfc4231_tc6", key, 131, (const uint8_t *)tc6, strlen(tc6),
        "60e431591ee0b67f0d8a26aacbf5b77f8e0bc6213728c5140546040f0ee37f54");
    check_hmac("hmac_rfc4231_tc7", key, 131, (const uint8_t *)tc7, strlen(tc7),
        "9b09ffa71b942fcb27635fbcd5b0e944bfdc63644f0713938a7f51535c3a35e2");
}

int main(void) {
    printf("=== EIPC HMAC Tests ===\n");

    test_hmac_sign_verify();
    test_hmac_tampered_data();
    test_hmac_wrong_key();
    test_hmac_known_vector();
    test_hmac_rfc4231();

    printf("\nResults: %d passed, %d failed\n", g_pass, g_fail);
    return g_fail > 0 ? 1 : 0;
}
