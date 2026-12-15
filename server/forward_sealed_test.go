package main

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"testing"
	"time"
)

func TestForwardSealed(t *testing.T) {
	key := make([]byte, 32)
	b, _ := aes.NewCipher(key)
	a, _ := cipher.NewGCM(b)
	nonce := make([]byte, 12)
	user := "fixture"
	path := "providers/" + sessionHash(user) + ".enc"
	clear, _ := json.Marshal(providerCredential{Subject: "test", AccessToken: "synthetic", RefreshToken: "synthetic", ClientID: "fixture", TokenType: "Bearer", ExpiresIn: 60, Expires: time.Unix(1, 0).UTC()})
	sealed := a.Seal(nonce, nonce, clear, []byte(user))
	wire := append(append(append([]byte{}, key...), []byte(user+"\x00")...), sealed...)
	if _, err := validateForward(path, wire); err != nil {
		t.Fatal(err)
	}
	wire[len(wire)-1] ^= 1
	if _, err := validateForward(path, wire); err == nil {
		t.Fatal("accepted changed ciphertext")
	}
}
