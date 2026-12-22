// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project
// ISO/IEC 25000 | ISO/IEC/IEEE 15288:2023

#ifndef EIPC_JSON_INTERNAL_H
#define EIPC_JSON_INTERNAL_H

#include <stddef.h>

/* Copy src into dst (dst_size bytes, always NUL-terminated) with " \ \n
 * \r and \t escaped for a JSON string; return the length written. The
 * output stops early, at a whole escape, when dst is full: a dst of twice
 * strlen(src) + 1 bytes always holds the whole value. */
size_t eipc_json_escape(const char *src, char *dst, size_t dst_size);

#endif
