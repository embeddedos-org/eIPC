// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package encryption

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"io"
	"testing"
)

func TestEncryptDecrypt(t *testing.T) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	plaintext := []byte("hello EIPC encryption")

	ciphertext, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	if bytes.Equal(ciphertext[NonceSize:], plaintext) {
		t.Error("ciphertext should not equal plaintext")
	}

	decrypted, err := Decrypt(key, ciphertext)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}

	if !bytes.Equal(decrypted, plaintext) {
		t.Errorf("decrypted %q != plaintext %q", decrypted, plaintext)
	}
}

func TestEncrypt_WrongKeySize(t *testing.T) {
	_, err := Encrypt([]byte("short"), []byte("data"))
	if err == nil {
		t.Fatal("expected error for wrong key size")
	}
}

func TestDecrypt_WrongKey(t *testing.T) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	ciphertext, err := Encrypt(key, []byte("secret data"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	wrongKey := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, wrongKey); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	_, err = Decrypt(wrongKey, ciphertext)
	if err == nil {
		t.Fatal("expected error for wrong key")
	}
}

func TestDecrypt_TamperedCiphertext(t *testing.T) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	ciphertext, err := Encrypt(key, []byte("secret data"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	// Tamper with the ciphertext (not the nonce)
	if len(ciphertext) > NonceSize+1 {
		ciphertext[NonceSize+1] ^= 0xff
	}

	_, err = Decrypt(key, ciphertext)
	if err == nil {
		t.Fatal("expected error for tampered ciphertext")
	}
}

func TestDecrypt_TooShort(t *testing.T) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	_, err := Decrypt(key, []byte{1, 2, 3})
	if err == nil {
		t.Fatal("expected error for ciphertext too short")
	}
}

func TestEncryptDecrypt_EmptyPlaintext(t *testing.T) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	ciphertext, err := Encrypt(key, []byte{})
	if err != nil {
		t.Fatalf("Encrypt empty: %v", err)
	}

	decrypted, err := Decrypt(key, ciphertext)
	if err != nil {
		t.Fatalf("Decrypt empty: %v", err)
	}

	if len(decrypted) != 0 {
		t.Errorf("expected empty plaintext, got %d bytes", len(decrypted))
	}
}

func TestEncryptDecrypt_LargePayload(t *testing.T) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	plaintext := make([]byte, 1<<16) // 64KB
	if _, err := io.ReadFull(rand.Reader, plaintext); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	ciphertext, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt large: %v", err)
	}

	decrypted, err := Decrypt(key, ciphertext)
	if err != nil {
		t.Fatalf("Decrypt large: %v", err)
	}

	if !bytes.Equal(decrypted, plaintext) {
		t.Error("large payload round-trip failed")
	}
}

func TestEncrypt_UniqueNonces(t *testing.T) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	ct1, err := Encrypt(key, []byte("same data"))
	if err != nil {
		t.Fatalf("Encrypt 1: %v", err)
	}
	ct2, err := Encrypt(key, []byte("same data"))
	if err != nil {
		t.Fatalf("Encrypt 2: %v", err)
	}

	if bytes.Equal(ct1, ct2) {
		t.Error("two encryptions of same data should produce different ciphertexts (different nonces)")
	}
}

// TestEncrypt_OutputFormat pins the [nonce:12][ciphertext+tag] layout by
// opening Encrypt's output with crypto/cipher directly.
func TestEncrypt_OutputFormat(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i)
	}
	for _, n := range []int{0, 1, 64, 4096} {
		plaintext := bytes.Repeat([]byte{0xA5}, n)
		ct, err := Encrypt(key, plaintext)
		if err != nil {
			t.Fatalf("Encrypt(%d bytes): %v", n, err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			t.Fatal(err)
		}
		if want := NonceSize + n + gcm.Overhead(); len(ct) != want {
			t.Fatalf("len(Encrypt(%d bytes)) = %d, want %d", n, len(ct), want)
		}
		got, err := gcm.Open(nil, ct[:NonceSize], ct[NonceSize:], nil)
		if err != nil {
			t.Fatalf("stdlib Open of Encrypt(%d bytes): %v", n, err)
		}
		if !bytes.Equal(got, plaintext) {
			t.Fatalf("stdlib Open of Encrypt(%d bytes) returned different plaintext", n)
		}
	}
}

var benchSizes = []struct {
	name string
	size int
}{
	{"64B", 64},
	{"4KB", 4 << 10},
	{"64KB", 64 << 10},
}

func BenchmarkEncrypt(b *testing.B) {
	key := make([]byte, KeySize)
	for _, s := range benchSizes {
		b.Run(s.name, func(b *testing.B) {
			plaintext := make([]byte, s.size)
			b.SetBytes(int64(s.size))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := Encrypt(key, plaintext); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkDecrypt(b *testing.B) {
	key := make([]byte, KeySize)
	for _, s := range benchSizes {
		b.Run(s.name, func(b *testing.B) {
			ct, err := Encrypt(key, make([]byte, s.size))
			if err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(s.size))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := Decrypt(key, ct); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
