package keygen

import (
	"crypto/ecdh"
	"encoding/base64"
	"io"
	"regexp"
	"testing"
	"time"
)

func fresh(t *testing.T) PrivateKey {
	t.Helper()
	k, err := newPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}
func TestEveryPosition(t *testing.T) {
	for _, size := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096} {
		w := newKeyWalker(size)
		carry := PrivateKey{31: 64}
		for j := 0; j < 24; j++ {
			carry[j] = 255
		}
		carry[0] = 248
		if carry.add(8) != (PrivateKey{24: 1, 31: 64}) {
			t.Fatal("carry")
		}
		w.seek(carry)
		for j := 0; j < 3; j++ {
			start := w.next
			w.fill()
			for i := range w.public {
				k := w.private(i)
				ref, err := ecdh.X25519().NewPrivateKey(k[:])
				if err != nil || w.public[i] != Key(ref.PublicKey().Bytes()) || k != start.add(uint64(i)*8) {
					t.Fatalf("bad public size=%d batch=%d at %d", size, j, i)
				}
			}
			if w.next != start.add(uint64(size)*8) {
				t.Fatal("incorrect stride")
			}
		}
	}
}
func TestLongRun(t *testing.T) {
	w := newKeyWalker(DefaultBlock)
	for range 2000 {
		w.fill()
	}
	for i := range w.public {
		k := w.private(i)
		if k.Public() != w.public[i] {
			t.Fatal(i)
		}
	}
}
func TestResetBeforeDelivery(t *testing.T) {
	c := New(Options{Cores: 1}, 0)
	c.RegexpMap[regexp.MustCompile("^")] = &AtomicCounter{Value: 2}
	s := c.search()
	s.walker = newKeyWalker(32)
	for range 2 {
		start := s.walker.next
		if s.run(32, func(Pair) {
			if s.walker.next == start.add(32*8) {
				t.Fatal("missing reset")
			}
		}) != 1 {
			t.Fatal("unexpected attempts")
		}
	}
}
func TestRejectInvalid(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("mismatch permitted")
		}
	}()
	verified(fresh(t), Key{})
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
	p := fresh(t)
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
	k := fresh(t)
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

func TestReseedOnBoundary(t *testing.T) {
	w := newKeyWalker(64)
	var end PrivateKey
	for i := range end {
		end[i] = 255
	}
	end[0] = 248
	end[31] = 127
	w.seek(end)
	w.fill()
	if w.batchStart == end {
		t.Fatal("range crossing")
	}
	for i, pub := range w.public {
		k := w.private(i)
		if k[31]&192 != 64 || k[0]&7 != 0 || k.Public() != pub {
			t.Fatal(i)
		}
	}
}
func TestUppercaseFilter(t *testing.T) {
	c := New(Options{Cores: 1}, 0)
	c.WordMap["AB"] = &AtomicCounter{Value: 1}
	s := c.search()
	if s.prefix != "ab" || !s.filter.mayMatch(1<<52) {
		t.Fatal("upper-case search lost")
	}
}
func TestLongEstimate(t *testing.T) {
	if n := CalculateProbability("veryveryverylong", false); n != 1<<63-1 || EstimateDuration(n, 1) != time.Duration(1<<63-1) {
		t.Fatal(n)
	}
}

// A full final block may end exactly at the last clamped scalar. Its
// successor must restart, including when the step crossed a byte boundary.
func TestLastValidBlock(t *testing.T) {
	for _, size := range []int{32, 64, 128, 256, 512, 1024, 2048, 4096} {
		w := newKeyWalker(size)
		var start PrivateKey
		for i := range start {
			start[i] = 0xff
		}
		start[31] = 0x7f
		// 2^255 - 8*size. All supported block lengths fit in two low bytes.
		low := 65536 - size*walkerStep
		start[0], start[1] = byte(low), byte(low>>8)
		w.seek(start)
		w.fill()
		if w.batchStart != start || w.next != (PrivateKey{31: 0x80}) {
			t.Fatalf("missed last block of size %d", size)
		}
		for cycle := range 2 {
			if cycle == 1 {
				w.fill()
			}
			for _, i := range []int{0, 1, size/2 - 1, size / 2, size/2 + 1, size - 1} {
				k := w.private(i)
				if k[31]&192 != 64 || k[0]&7 != 0 || k.Public() != w.public[i] {
					t.Fatalf("size %d cycle %d position %d", size, cycle, i)
				}
			}
		}
	}
}
