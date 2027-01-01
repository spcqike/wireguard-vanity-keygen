package keygen

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Options struct
type Options struct {
	BlockSize     int
	LimitResults  int
	Threads       int
	CaseSensitive bool
	Cores         int
	Timeout       string
}

// Cruncher struct

// AtomicCounter struct
type AtomicCounter struct {
	Value int64
}

// Dec decrements the counter and returns the new value
func (a *AtomicCounter) Dec() int64 {
	return atomic.AddInt64(&a.Value, -1)
}

// Get returns the current value of the counter
func (a *AtomicCounter) Get() int64 {
	return atomic.LoadInt64(&a.Value)
}

// Cruncher struct
type Cruncher struct {
	Options
	WordMap   map[string]*AtomicCounter
	RegexpMap map[*regexp.Regexp]*AtomicCounter
	Attempts  atomic.Uint64
	Abort     atomic.Bool // set to true to abort processing
	timeout   time.Duration
	timedOut  atomic.Bool
}

// Pair struct
type Pair struct {
	Private string `json:"private"`
	Public  string `json:"public"`
}

// New returns a Cruncher
func New(options Options, timeout time.Duration) *Cruncher {
	return &Cruncher{
		Options:   options,
		WordMap:   make(map[string]*AtomicCounter),
		RegexpMap: make(map[*regexp.Regexp]*AtomicCounter),
		timeout:   timeout,
	}
}

// CalculateSpeed samples the real matcher with independent counters.
func (c *Cruncher) CalculateSpeed() (int64, time.Duration) {
	return c.measure(c.BlockSize, 2*time.Second)
}

func (c *Cruncher) measure(size int, duration time.Duration) (int64, time.Duration) {
	trial := New(c.Options, 0)
	trial.BlockSize = size
	for w := range c.WordMap {
		trial.WordMap[w] = &AtomicCounter{Value: 1 << 60}
	}
	for re := range c.RegexpMap {
		trial.RegexpMap[re] = &AtomicCounter{Value: 1 << 60}
	}
	if len(trial.WordMap)+len(trial.RegexpMap) == 0 {
		trial.WordMap["test"] = &AtomicCounter{Value: 1 << 60}
	}
	var total atomic.Int64
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < c.Cores; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := trial.search()
			var count int64
			for time.Since(start) < duration {
				count += int64(s.run(s.size, func(Pair) {}))
			}
			total.Add(count)
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	n := max(total.Load(), 1)
	return int64(float64(n) / elapsed.Seconds()), elapsed / time.Duration(n)
}

// CalculateProbability calculates the probability that a string
// can be found. Case-insensitive letter matches [a-z] can be
// found in upper and lowercase combinations, so have a higher
// chance of being found than [0-9], / or +, or case-sensitive matches.
func CalculateProbability(s string, caseSensitive bool) int64 {
	const nonAlphaProbability int64 = 64
	alphaProbability := nonAlphaProbability
	if !caseSensitive {
		// Either case of a letter matches, i.e. 2 of 64 Base64 characters.
		alphaProbability /= 2
	}
	ascii := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var p int64
	p = 1

	for _, char := range s {
		if !strings.Contains(ascii, string(char)) {
			p = p * nonAlphaProbability
		} else {
			p = p * alphaProbability
		}
	}

	return p
}

// CollectToSlice will run till all the matching keys were calculated. This can take some time
func (c *Cruncher) CollectToSlice() []Pair {
	var matches []Pair
	var mu sync.Mutex
	c.Find(func(match Pair) {
		mu.Lock()
		matches = append(matches, match)
		mu.Unlock()
	})
	return matches
}

// Find will invoke a callback function for each match to support some interactivity or at least feedback
func (c *Cruncher) Find(cb func(match Pair)) {
	c.FindTracked(func(p Pair, _ *AtomicCounter) { cb(p) })
}

// FindTracked identifies the exact counter claimed, including overlapping patterns.
func (c *Cruncher) FindTracked(cb func(Pair, *AtomicCounter)) {
	var wg sync.WaitGroup

	if c.timeout > 0 {
		timer := time.AfterFunc(c.timeout, func() { c.timedOut.Store(true); c.Abort.Store(true) })
		defer timer.Stop()
	}
	for i := 0; i < c.Cores; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := c.search()
			for !c.Abort.Load() && s.active() {
				var hit Pair
				n := s.run(s.size, func(p Pair) { hit = p })
				c.Attempts.Add(uint64(n))
				if hit.Public != "" {
					cb(hit, s.last)
				}
			}
		}()
	}
	wg.Wait()
	if c.timedOut.Load() {
		fmt.Printf("Timed out after %v\n", c.timeout)
	}
}
