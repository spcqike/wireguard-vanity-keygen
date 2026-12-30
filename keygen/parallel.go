package keygen

import (
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Accelerator owns a fixed-size batch of independent key pairs. There is
// exactly one caller at a time, including in hybrid mode.
type Accelerator interface {
	Public(secrets, public []byte) error
	BatchSize() int
}

type batch struct {
	gpu             Accelerator
	secrets, public []byte
}

func newBatch(g Accelerator) *batch {
	n := g.BatchSize() * KeySize
	return &batch{g, make([]byte, n), make([]byte, n)}
}

func (b *batch) generate() error {
	if _, err := rand.Read(b.secrets); err != nil {
		return err
	}
	for i := 0; i < len(b.secrets); i += KeySize {
		b.secrets[i] &= 248
		b.secrets[i+31] = b.secrets[i+31]&127 | 64
	}
	return b.gpu.Public(b.secrets, b.public)
}

var ErrMismatch = errors.New("Vulkan X25519 result differs from the CPU reference")

// SelfTest compares the entire first batch with a separate X25519
// implementation. Test keys never enter the search or benchmark.
func SelfTest(g Accelerator) error {
	b := newBatch(g)
	defer clear(b.secrets)
	if err := b.generate(); err != nil {
		return err
	}
	for i := 0; i < len(b.secrets); i += KeySize {
		ref, err := ecdh.X25519().NewPrivateKey(b.secrets[i : i+KeySize])
		if err != nil {
			return err
		}
		if Key(ref.PublicKey().Bytes()) != Key(b.public[i:]) {
			return fmt.Errorf("%w at self-test index %d", ErrMismatch, i/KeySize)
		}
	}
	return nil
}

func (b *batch) step(c *Cruncher, cb func(Pair), buf []byte) (int, error) {
	defer clear(b.secrets)
	if err := b.generate(); err != nil {
		return 0, err
	}
	var err error
	var k PrivateKey
	var p Key
	defer clear(k[:])
	checked := func(hit Pair) {
		// Never emit a GPU match unless the existing Go implementation agrees.
		if k.Public() != p {
			err = ErrMismatch
			return
		}
		cb(hit)
	}
	for i := 0; i < len(b.secrets); i += KeySize {
		k = PrivateKey(b.secrets[i:])
		p = Key(b.public[i:])
		if i == 0 && k.Public() != p {
			return 0, ErrMismatch
		}
		if c.Abort.Load() {
			return i / KeySize, nil
		}
		if c.consider(k, p, checked, buf) {
			c.Abort.Store(true)
			return i / KeySize, nil
		}
		if err != nil {
			return 0, err
		}
	}
	return len(b.secrets) / KeySize, nil
}

type Stats struct {
	CPU      int64   `json:"cpu_attempts"`
	GPU      int64   `json:"gpu_attempts"`
	Batches  int64   `json:"gpu_batches"`
	Elapsed  float64 `json:"seconds"`
	TimedOut bool    `json:"-"`
}

func (s Stats) Rate() float64 { return float64(s.CPU+s.GPU) / s.Elapsed }

// Run starts independent CPU workers and one optional GPU worker. Counters
// are worker-local until shutdown. Run includes the final batch in the time.
// In a timed sample the last block is always counted in full.
func (c *Cruncher) Run(g Accelerator, cb func(Pair), sample bool) (Stats, error) {
	var wg sync.WaitGroup
	var s Stats
	var gpuErr error
	var cpu atomic.Int64
	var end atomic.Bool
	var mu sync.Mutex
	emit := func(p Pair) {
		mu.Lock()
		defer mu.Unlock()
		cb(p)
	}
	var b *batch
	if g != nil {
		b = newBatch(g)
	}
	if c.Cores == 0 && b == nil {
		return s, errors.New("no workers")
	}
	start := time.Now()
	if c.timeout > 0 {
		timer := time.AfterFunc(c.timeout, func() {
			end.Store(true)
			if !sample {
				c.Abort.Store(true)
			}
		})
		defer timer.Stop()
	}
	for i := 0; i < c.Cores; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var n int64
			var buf [44]byte
			for !end.Load() && !c.Abort.Load() {
				if c.crunch(emit, buf[:]) {
					c.Abort.Store(true)
					break
				}
				n++
			}
			cpu.Add(n)
		}()
	}
	if b != nil {
		var buf [44]byte
		for !end.Load() && !c.Abort.Load() {
			count, err := b.step(c, emit, buf[:])
			if err != nil {
				c.Abort.Store(true)
				gpuErr = err
				break
			}
			s.GPU += int64(count)
			s.Batches++
		}
	}
	wg.Wait()
	s.Elapsed = time.Since(start).Seconds()
	s.TimedOut = end.Load()
	s.CPU = cpu.Load()
	return s, gpuErr
}

// Measure uses the same generation and prefix path as a search. No key
// material is retained in Stats or sent to the caller.
func Measure(cores int, g Accelerator, prefix string, d time.Duration) (Stats, error) {
	if d <= 0 {
		return Stats{}, errors.New("measurement duration must be positive")
	}
	c := New(Options{Cores: cores}, d)
	c.WordMap[prefix] = &AtomicCounter{Value: 1 << 60}
	return c.Run(g, func(Pair) {}, true)
}
