package crypto

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestCipherRoundTripHexAndBase64(t *testing.T) {
	rawKey := bytes.Repeat([]byte{0x42}, 32)
	hexKey := hex.EncodeToString(rawKey)
	b64Key := base64.StdEncoding.EncodeToString(rawKey)

	for _, key := range []string{hexKey, b64Key} {
		c, err := NewCipher(key)
		if err != nil {
			t.Fatalf("NewCipher failed: %v", err)
		}
		secret := []byte(`{"access_token":"abc","refresh_token":"xyz"}`)
		enc, err := c.Encrypt(secret)
		if err != nil {
			t.Fatalf("Encrypt failed: %v", err)
		}
		if bytes.Equal(enc, secret) {
			t.Fatalf("expected ciphertext to differ from plaintext")
		}
		dec, err := c.Decrypt(enc)
		if err != nil {
			t.Fatalf("Decrypt failed: %v", err)
		}
		if !bytes.Equal(dec, secret) {
			t.Fatalf("got %q, want %q", dec, secret)
		}
	}
}

func TestCipherRejectsInvalidKeyAndShortCiphertext(t *testing.T) {
	if _, err := NewCipher("short"); err == nil {
		t.Fatalf("expected error for invalid key")
	}
	c, err := NewCipher(hex.EncodeToString(bytes.Repeat([]byte{0x01}, 32)))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := c.Decrypt([]byte("tiny")); err == nil {
		t.Fatalf("expected error for short ciphertext")
	}
}
