package gpu

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"os"
	"strconv"
	"testing"
)

func TestVulkanPublic(t *testing.T) {
	if os.Getenv("WG_TEST_GPU") == "" {
		t.Skip("set WG_TEST_GPU to an adapter index")
	}
	index, err := strconv.Atoi(os.Getenv("WG_TEST_GPU"))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{64, 4096} {
		b, err := Open(index, n)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(b.Info)
		for j := 0; j < 2; j++ {
			keys, out := make([]byte, n*32), make([]byte, n*32)
			rand.Read(keys)
			if err := b.Public(keys, out); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < len(keys); i += 32 {
				k, err := ecdh.X25519().NewPrivateKey(keys[i : i+32])
				if err != nil || !bytes.Equal(k.PublicKey().Bytes(), out[i:i+32]) {
					t.Fatalf("public key mismatch at batch %d item %d", j, i/32)
				}
			}
			clear(keys)
		}
		b.Close()
	}
}
