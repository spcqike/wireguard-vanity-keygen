package keygen

import (
	"crypto/ecdh"
	"encoding/base64"
	"io"
	"regexp"
	"testing"
)

func TestEveryPosition(t *testing.T) {
	var b block
	carry := PrivateKey{31: 64}
	for j := 0; j < 24; j++ {
		carry[j] = 255
	}
	carry[0] = 248
	if carry.offset(1) != (PrivateKey{24: 1, 31: 64}) {
		t.Fatal("carry")
	}
	end := PrivateKey{}
	for j := range end {
		end[j] = 255
	}
	end[0] = 248
	end[31] = 127
	if end.offset(1)[31] != 128 {
		t.Fatal("overflow")
	}
	for _, start := range []PrivateKey{fresh(blockSize), carry, {31: 64}, end} {
		n := blockSize
		if start == end {
			n = 1
		}
		inv := b.prepare(start, n)
		for i := n - 1; i >= 0; i-- {
			k := start.offset(i)
			ref, err := ecdh.X25519().NewPrivateKey(k[:])
			if err != nil || b.public(i, &inv) != Key(ref.PublicKey().Bytes()) {
				t.Fatalf("bad public at %d", i)
			}
		}
	}
}
func TestRejectInvalid(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("mismatch permitted")
		}
	}()
	verified(fresh(1), Key{})
}
func TestSeparateResults(t *testing.T) {
	c := New(Options{Cores: 4}, 0)
	c.WordMap["a"] = &AtomicCounter{Value: 20}
	c.RegexpMap[regexp.MustCompile("(?i)^a")] = &AtomicCounter{Value: 20}
	got := c.CollectToSlice()
	if len(got) != 40 {
		t.Fatal("missing results")
	}
	seen := map[string]bool{}
	for _, p := range got {
		raw, err := base64.StdEncoding.DecodeString(p.Private)
		if err != nil || len(raw) != 32 || raw[0]&7 != 0 || raw[31]&192 != 64 {
			t.Fatal("invalid private")
		}
		k := PrivateKey(raw)
		if seen[p.Public] || k.Public().String() != p.Public {
			t.Fatal("duplicate or wrong result")
		}
		seen[p.Public] = true
	}
}
func TestFullPrefix(t *testing.T) {
	p := fresh(1)
	pub := p.Public()
	for i := 1; i <= 44; i++ {
		c := New(Options{CaseSensitive: true}, 0)
		c.WordMap[pub.String()[:i]] = &AtomicCounter{Value: 1}
		if c.search().match(pub) == nil {
			t.Fatalf("prefix %d", i)
		}
	}
}

func TestBlockChoices(t *testing.T) {
	for _, n := range []int{-1, 1, 63, 255, 1025, 4097, 8192} {
		if ValidBlock(n) {
			t.Fatal(n)
		}
	}
	for _, n := range []int{64, 128, 256, 512, 1024, 2048, 4096} {
		c := New(Options{Cores: 2, BlockSize: n}, 0)
		c.WordMap["ab"] = &AtomicCounter{Value: 2}
		if c.search().size != n {
			t.Fatal(n)
		}
		c.measure(n, 1000000)
		if c.WordMap["ab"].Get() != 2 || len(c.CollectToSlice()) != 2 {
			t.Fatal(n)
		}
	}
	if summarizeBlocks(io.Discard, []int{64, 1024}, map[int][]int64{64: {1, 999, 3}, 1024: {6, 5, 4}}) != 1024 {
		t.Fatal("median")
	}
}

func TestMultiPrefixLookup(t *testing.T) {
	k := fresh(1)
	pub := k.Public()
	w := pub.String()
	c := New(Options{CaseSensitive: true}, 0)
	for _, n := range []int{1, 4, 5, 7, 43, 44} {
		c.WordMap[w[:n]] = &AtomicCounter{Value: 1}
	}
	s := c.search()
	for _, n := range []int{44, 43, 7, 5, 4, 1} {
		a := s.match(pub)
		if a != c.WordMap[w[:n]] {
			t.Fatalf("expected length %d", n)
		}
		a.Dec()
	}
	if s.match(pub) != nil || s.active() {
		t.Fatal("exhausted target still active")
	}
}
