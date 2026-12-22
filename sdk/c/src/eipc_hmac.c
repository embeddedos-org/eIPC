// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

/*
 * EIPC HMAC-SHA256 Implementation
 * Standard HMAC construction per RFC 2104 using the internal SHA-256.
 */

#include "eipc_sha256.h"
#include "eipc.h"
#include <string.h>

#define HMAC_BLOCK_SIZE 64
#define HMAC_HASH_SIZE  32

void eipc_hmac_sign(const uint8_t *key, size_t key_len,
                    const uint8_t *data, size_t data_len,
                    uint8_t mac[32]) {
    uint8_t k[HMAC_BLOCK_SIZE];
    uint8_t ipad[HMAC_BLOCK_SIZE];
    uint8_t opad[HMAC_BLOCK_SIZE];
    uint8_t inner_hash[HMAC_HASH_SIZE];
    eipc_sha256_ctx ctx;
    size_t i;

    memset(k, 0, HMAC_BLOCK_SIZE);

    if (key_len > HMAC_BLOCK_SIZE) {
        eipc_sha256(key, key_len, k);
    } else {
        memcpy(k, key, key_len);
    }

    for (i = 0; i < HMAC_BLOCK_SIZE; i++) {
        ipad[i] = k[i] ^ 0x36;
        opad[i] = k[i] ^ 0x5c;
    }

    /* Inner hash: SHA256(ipad_key || data). Streamed through the
       incremental SHA-256 so the message is never copied, whatever its
       length, and no stack buffer or allocation is needed for it. */
    eipc_sha256_init(&ctx);
    eipc_sha256_update(&ctx, ipad, HMAC_BLOCK_SIZE);
    eipc_sha256_update(&ctx, data, data_len);
    eipc_sha256_final(&ctx, inner_hash);

    /* Outer hash: SHA256(opad_key || inner_hash) */
    eipc_sha256_init(&ctx);
    eipc_sha256_update(&ctx, opad, HMAC_BLOCK_SIZE);
    eipc_sha256_update(&ctx, inner_hash, HMAC_HASH_SIZE);
    eipc_sha256_final(&ctx, mac);

    /* Scrub sensitive data */
    memset(k, 0, sizeof(k));
    memset(ipad, 0, sizeof(ipad));
    memset(opad, 0, sizeof(opad));
    memset(inner_hash, 0, sizeof(inner_hash));
    memset(&ctx, 0, sizeof(ctx));
}

bool eipc_hmac_verify(const uint8_t *key, size_t key_len,
                      const uint8_t *data, size_t data_len,
                      const uint8_t mac[32]) {
    uint8_t computed[32];
    volatile uint8_t diff = 0;
    int i;

    eipc_hmac_sign(key, key_len, data, data_len, computed);

    /* Constant-time comparison to prevent timing attacks */
    for (i = 0; i < 32; i++) {
        diff |= computed[i] ^ mac[i];
    }

    memset(computed, 0, sizeof(computed));
    return diff == 0;
}
