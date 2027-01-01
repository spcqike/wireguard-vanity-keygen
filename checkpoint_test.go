package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
)

func TestCheckpointResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	f, err := openCheckpoint(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.lock.Close()
	if other, e := openCheckpoint(path); e == nil {
		other.lock.Close()
		t.Fatal("concurrent writer")
	}
	o := keygen.Options{Cores: 3, LimitResults: 3}
	makeJob := func() (*keygen.Cruncher, []target) {
		c := keygen.New(o, 100*time.Millisecond)
		var ts []target
		for _, w := range []string{"a", "aaaaaaaaaaaaaaaaaaaaaa"} {
			a := &keygen.AtomicCounter{Value: 3}
			c.WordMap[w] = a
			ts = append(ts, target{w, a, func(pub string) bool { return strings.HasPrefix(pub, w) }})
		}
		return c, ts
	}
	c, ts := makeJob()
	p := newProgress(o, ts)
	p.Status = "running"
	if err = f.save(&p); err != nil {
		t.Fatal(err)
	}
	if err = runSearch(c, ts, &p, f, false); err != nil {
		t.Fatal(err)
	}
	var saved progress
	if err = f.load(&saved); err != nil {
		t.Fatal(err)
	}
	_, targets := makeJob()
	if err = saved.restore(targets); err != nil {
		t.Fatal(err)
	}
	if saved.Status != "paused" || len(saved.Results) != 3 || saved.Attempts == 0 || targets[0].counter.Get() != 0 || targets[1].counter.Get() != 3 {
		t.Fatal("inconsistent progress")
	}
	saved.Results[0].Public = "invalid"
	if saved.restore(targets) == nil {
		t.Fatal("invalid public accepted")
	}
	if err = os.WriteFile(path, []byte("external change"), 0600); err != nil {
		t.Fatal(err)
	}
	if f.save(&p) == nil {
		t.Fatal("clobbered external change")
	}
}
