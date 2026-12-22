// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package integrity

import "testing"

// benchSizes covers a small control frame, a typical message and a
// frame at the protocol's 1 MB maximum.
var benchSizes = []struct {
	name string
	size int
}{
	{"64B", 64},
	{"4KB", 4 << 10},
	{"1MB", 1 << 20},
}

func benchInput(size int) (key, data []byte) {
	key = []byte("bench-key-32-bytes-long-abcdefgh")
	data = make([]byte, size)
	for i := range data {
		data[i] = byte(i)
	}
	return key, data
}

func BenchmarkSign(b *testing.B) {
	for _, bs := range benchSizes {
		b.Run(bs.name, func(b *testing.B) {
			key, data := benchInput(bs.size)
			b.SetBytes(int64(bs.size))
			b.ReportAllocs()
			for b.Loop() {
				Sign(key, data)
			}
		})
	}
}

func BenchmarkVerify(b *testing.B) {
	for _, bs := range benchSizes {
		b.Run(bs.name, func(b *testing.B) {
			key, data := benchInput(bs.size)
			mac := Sign(key, data)
			b.SetBytes(int64(bs.size))
			b.ReportAllocs()
			for b.Loop() {
				if !Verify(key, data, mac) {
					b.Fatal("Verify rejected a valid MAC")
				}
			}
		})
	}
}
