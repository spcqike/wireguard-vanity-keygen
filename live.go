package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
)

// Only the event loop owns the JSON state. After a stop it drains every
// callback from the in-flight blocks before marking the session paused.
func runSearch(c *keygen.Cruncher, targets []target, p *progress, file *checkpoint, summary bool) error {
	ids := make(map[*keygen.AtomicCounter]int)
	for i, t := range targets {
		ids[t.counter] = i
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	hits := make(chan savedHit, c.Cores)
	start := time.Now()
	baseAttempts, baseElapsed := p.Attempts, p.Elapsed
	update := func() {
		p.Attempts = baseAttempts + c.Attempts.Load()
		p.Elapsed = baseElapsed + time.Since(start).Milliseconds()
	}
	var saveErr error
	save := func() {
		update()
		if file != nil && saveErr == nil {
			if err := file.save(p); err != nil {
				c.Abort.Store(true)
				saveErr = fmt.Errorf("save failed, new results may be missing. Check the last saved file: %w", err)
			}
		}
	}
	var prev uint64
	last := start
	lastSave := start
	width := 0
	info, _ := os.Stderr.Stat()
	tty := info != nil && info.Mode()&os.ModeCharDevice != 0
	clearLine := func() {
		if width > 0 {
			fmt.Fprint(os.Stderr, "\r", strings.Repeat(" ", width), "\r")
			width = 0
		}
	}
	completed := 0
	for _, count := range p.Counts {
		if count == p.Limit {
			completed++
		}
	}
	many := len(p.Patterns) > 4
	rate := int64(0)
	show := func(final bool) {
		update()
		now := time.Now()
		count := p.Attempts - baseAttempts
		if delta := now.Sub(last); delta >= 500*time.Millisecond || (final && prev == 0 && delta > 0) {
			rate = int64(float64(count-prev) / delta.Seconds())
			prev, last = count, now
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s | %s | %s keys/s | %s checked", p.Status, (time.Duration(p.Elapsed) * time.Millisecond).Round(time.Second), keygen.NumberFormat(rate), keygen.NumberFormat(int64(p.Attempts)))
		fmt.Fprintf(&b, " | %d/%d targets", completed, len(p.Patterns))
		if !many {
			for i, name := range p.Patterns {
				fmt.Fprintf(&b, " | %q %d/%d", name, p.Counts[i], p.Limit)
			}
		}
		clearLine()
		if tty && !final {
			width = b.Len()
			fmt.Fprint(os.Stderr, b.String())
		} else {
			fmt.Fprintln(os.Stderr, b.String())
		}
	}
	show(false)
	go func() {
		c.FindTracked(func(pair keygen.Pair, a *keygen.AtomicCounter) { hits <- savedHit{pair, ids[a]} })
		close(hits)
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for hits != nil {
		select {
		case <-stop:
			c.Abort.Store(true)
			p.Status = "stopping"
		case <-tick.C:
			show(false)
			if file != nil && time.Since(lastSave) >= time.Minute {
				save()
				lastSave = time.Now()
			}
		case hit, ok := <-hits:
			if !ok {
				hits = nil
				continue
			}
			p.Counts[hit.Target]++
			if p.Counts[hit.Target] == p.Limit {
				completed++
			}
			if file != nil || summary {
				p.Results = append(p.Results, hit)
			}
			if file != nil {
				save()
				lastSave = time.Now()
			} else if !summary {
				clearLine()
				printPair(hit.Pair)
			}
			if many && saveErr == nil {
				clearLine()
				fmt.Fprintf(os.Stderr, "%d/%d targets | %q %d/%d\n", completed, len(p.Patterns), p.Patterns[hit.Target], p.Counts[hit.Target], p.Limit)
			}
		}
	}
	p.Status = "paused"
	if p.complete() {
		p.Status = "complete"
	}
	save()
	if saveErr != nil {
		p.Status = "save failed"
	}
	show(true)
	if saveErr != nil {
		return saveErr
	}
	if file != nil {
		fmt.Printf("Results written to %s\n", file.path)
	} else if summary {
		for _, h := range p.Results {
			printPair(h.Pair)
		}
	}
	return nil
}
func printPair(p keygen.Pair) { fmt.Printf("private: %s   public: %s\n", p.Private, p.Public) }
