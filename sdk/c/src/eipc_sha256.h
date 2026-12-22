// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

#ifndef EIPC_SHA256_INTERNAL_H
#define EIPC_SHA256_INTERNAL_H

#include <stdint.h>
#include <stddef.h>

void eipc_sha256(const uint8_t *data, size_t len, uint8_t out[32]);

/* Incremental SHA-256, for callers inside the SDK that hash data in pieces
 * (eipc_hmac_sign). Internal, like the rest of this header: not part of the
 * installed public API. */
typedef struct {
    uint32_t state[8];
    uint8_t  block[64];
    uint64_t total_bits;
    size_t   block_len;
} eipc_sha256_ctx;

void eipc_sha256_init(eipc_sha256_ctx *ctx);
void eipc_sha256_update(eipc_sha256_ctx *ctx, const uint8_t *data, size_t len);
void eipc_sha256_final(eipc_sha256_ctx *ctx, uint8_t hash[32]);

#endif
