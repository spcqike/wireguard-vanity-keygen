package keygen

import (
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Simulate an adapter to test the scheduler without a Vulkan installation.
type mockGPU struct {
	corrupt  bool
	broken   bool
	retained []byte
}

func (g *mockGPU) BatchSize() int { return 64 }
func (g *mockGPU) Public(keys, out []byte) error {
	g.retained = keys
	if g.broken {
		return errors.New("device lost")
	}
	for i := 0; i < len(keys); i += 32 {
		k := PrivateKey(keys[i:])
		p := k.Public()
		if g.corrupt && i == 32 {
			p[0] ^= 1
		}
		copy(out[i:], p[:])
	}
	return nil
}
func (g *mockGPU) wiped(t *testing.T) {
	for _, v := range g.retained {
		if v != 0 {
			t.Fatal("input not cleared")
		}
	}
}

func TestGPUFailure(t *testing.T) {
	g := &mockGPU{corrupt: true}
	if !errors.Is(SelfTest(g), ErrMismatch) {
		t.Fatal("self-test accepted incorrect result")
	}
	g.wiped(t)
	c := New(Options{}, time.Second)
	c.RegexpMap[regexp.MustCompile("^.")] = &AtomicCounter{Value: 5}
	n := 0
	_, err := c.Run(g, func(Pair) { n++ }, false)
	if !errors.Is(err, ErrMismatch) || n != 1 {
		t.Fatal("incorrect hit was not blocked")
	}
	g.wiped(t)
	g.broken = true
	if _, err := Measure(2, g, "vpn", time.Second); err == nil {
		t.Fatal("device error not propagated")
	}
	g.wiped(t)
}
func TestHybridQuota(t *testing.T) {
	g := &mockGPU{}
	for _, cores := range []int{0, 3} {
		c := New(Options{Cores: cores}, 3*time.Second)
		c.WordMap["a"] = &AtomicCounter{Value: 10}
		c.RegexpMap[regexp.MustCompile("^[bc]")] = &AtomicCounter{Value: 10}
		var hits []Pair
		stats, err := c.Run(g, func(p Pair) { hits = append(hits, p) }, false)
		if err != nil || len(hits) != 20 || stats.TimedOut {
			t.Fatalf("hits=%d error=%v", len(hits), err)
		}
		count := 0
		for _, p := range hits {
			secret, err := base64.StdEncoding.DecodeString(p.Private)
			if err != nil || len(secret) != 32 || secret[0]&7 != 0 || secret[31]&192 != 64 {
				t.Fatal("invalid secret")
			}
			k := PrivateKey(secret)
			if k.Public().String() != p.Public {
				t.Fatal("invalid public key")
			}
			switch strings.ToLower(p.Public[:1]) {
			case "a":
				count++
			case "b", "c":
			default:
				t.Fatal("wrong prefix")
			}
		}
		if count != 10 {
			t.Fatal("incorrect per-word quota")
		}
		g.wiped(t)
	}
}
func TestHybridTimeoutAndMeasure(t *testing.T) {
	g := &mockGPU{}
	c := New(Options{Cores: 1}, 10*time.Millisecond)
	c.WordMap["neverappearsinbase64!"] = &AtomicCounter{Value: 1}
	s, err := c.Run(g, func(Pair) { t.Error("unexpected hit") }, false)
	if err != nil || !s.TimedOut {
		t.Fatal("timeout failed")
	}
	s, err = Measure(2, g, "vpn", 100*time.Millisecond)
	if err != nil || s.GPU == 0 || s.GPU != s.Batches*64 || s.CPU == 0 || s.Rate() <= 0 {
		t.Fatal("missing counts")
	}
	g.wiped(t)
}
