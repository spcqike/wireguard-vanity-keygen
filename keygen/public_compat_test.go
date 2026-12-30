package keygen

import (
	"bytes"
	"crypto/ecdh"
	"testing"
)

func TestWireGuardPublicMatchesX25519(t *testing.T) {
	for i := 0; i < 1024; i++ {
		k, err := newPrivateKey()
		if err != nil {
			t.Fatal(err)
		}
		priv, err := ecdh.X25519().NewPrivateKey(k[:])
		if err != nil {
			t.Fatal(err)
		}
		got := k.Public()
		if !bytes.Equal(got[:], priv.PublicKey().Bytes()) {
			t.Fatalf("public key mismatch at sample %d", i)
		}
	}
}
