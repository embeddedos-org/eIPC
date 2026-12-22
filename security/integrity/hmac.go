// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package integrity

import (
	"crypto/hmac"
	"crypto/sha256"
)

// Sign computes HMAC-SHA256 over data using the given key.
func Sign(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

// Verify checks that the provided mac matches the HMAC-SHA256 of data under key.
func Verify(key, data, mac []byte) bool {
	expected := Sign(key, data)
	return hmac.Equal(expected, mac)
}

// SignParts computes HMAC-SHA256 under key over the concatenation of
// parts, without copying them into one buffer first. The result equals
// Sign(key, data) where data is the parts joined in order; with no parts
// it is the HMAC of empty input.
func SignParts(key []byte, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, key)
	for _, p := range parts {
		mac.Write(p)
	}
	return mac.Sum(nil)
}

// VerifyParts checks, in constant time, that mac matches the HMAC-SHA256
// under key of the concatenation of parts. It equals Verify(key, data, mac)
// where data is the parts joined in order.
func VerifyParts(key, mac []byte, parts ...[]byte) bool {
	return hmac.Equal(SignParts(key, parts...), mac)
}
