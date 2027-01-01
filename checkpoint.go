package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
	"github.com/gofrs/flock"
)

const format = "wg-vanity-search-v1"

type target struct {
	name    string
	counter *keygen.AtomicCounter
	matches func(string) bool
}
type savedHit struct {
	keygen.Pair
	Target int `json:"patternIndex"`
}
type progress struct {
	Format   string     `json:"format"`
	Patterns []string   `json:"patterns"`
	Limit    int        `json:"limit"`
	Exact    bool       `json:"caseSensitive"`
	Threads  int        `json:"threads"`
	Block    int        `json:"block"`
	Status   string     `json:"status"`
	Attempts uint64     `json:"attempts"`
	Elapsed  int64      `json:"elapsedMs"`
	Counts   []int      `json:"counts"`
	Results  []savedHit `json:"results"`
}

func newProgress(o keygen.Options, t []target) progress {
	p := progress{Format: format, Limit: o.LimitResults, Exact: o.CaseSensitive, Threads: o.Cores, Block: o.BlockSize, Counts: make([]int, len(t)), Results: []savedHit{}}
	for _, a := range t {
		p.Patterns = append(p.Patterns, a.name)
	}
	return p
}
func (p *progress) complete() bool {
	for _, n := range p.Counts {
		if n < p.Limit {
			return false
		}
	}
	return true
}

var invalid = errors.New("invalid or incompatible checkpoint, expected an intact fast.4 search file")

func (p *progress) restore(t []target) error {
	if len(t) != len(p.Patterns) || len(t) != len(p.Counts) {
		return invalid
	}
	counts := make([]int, len(t))
	seen := map[string]bool{}
	for _, h := range p.Results {
		i := h.Target
		if i < 0 || i >= len(t) || seen[h.Public] {
			return invalid
		}
		raw, err := base64.StdEncoding.Strict().DecodeString(h.Private)
		if err != nil || len(raw) != 32 || raw[0]&7 != 0 || raw[31]&192 != 64 || base64.StdEncoding.EncodeToString(raw) != h.Private {
			return invalid
		}
		k, err := ecdh.X25519().NewPrivateKey(raw)
		if err != nil || base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()) != h.Public {
			return invalid
		}
		pub := h.Public
		if !p.Exact {
			pub = strings.ToLower(pub)
		}
		if !t[i].matches(pub) {
			return invalid
		}
		counts[i]++
		seen[h.Public] = true
	}
	for i, a := range t {
		if a.name != p.Patterns[i] || counts[i] != p.Counts[i] || counts[i] > p.Limit {
			return invalid
		}
		a.counter.Value = int64(p.Limit - counts[i])
	}
	return nil
}

// Lock the stable sidecar because every save replaces the JSON file.
type checkpoint struct {
	path     string
	lock     *flock.Flock
	existing bool
	hash     [32]byte
}

func openCheckpoint(path string) (*checkpoint, error) {
	path = filepath.Clean(path)
	l := flock.New(path+".lock", flock.SetPermissions(0600))
	ok, err := l.TryLock()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("another process is using this checkpoint")
	}
	return &checkpoint{path: path, lock: l}, nil
}

func (f *checkpoint) read() ([]byte, error) {
	info, err := os.Lstat(f.path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("checkpoint must be a regular file, no symlinks")
	}
	return os.ReadFile(f.path)
}
func (f *checkpoint) load(p *progress) error {
	data, err := f.read()
	if err != nil {
		return err
	}
	// Do not silently interpret missing false/zero-valued settings as defaults.
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return invalid
	}
	for _, name := range []string{"caseSensitive", "block", "attempts", "elapsedMs", "status"} {
		if fields[name] == nil || string(fields[name]) == "null" {
			return invalid
		}
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(p) != nil || d.Decode(new(any)) != io.EOF || p.Format != format || p.Results == nil || len(p.Patterns) == 0 || p.Limit < 1 || p.Threads < 1 || p.Elapsed < 0 || len(p.Counts) != len(p.Patterns) {
		return invalid
	}
	if p.Status != "running" && p.Status != "paused" && p.Status != "stopping" && p.Status != "complete" {
		return invalid
	}
	if p.Status == "complete" && !p.complete() {
		return invalid
	}
	f.existing = true
	f.hash = sha256.Sum256(data)
	return nil
}
func (f *checkpoint) save(p *progress) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if !f.existing {
		if err := writeNewKeyFile(f.path, data); err != nil {
			return fmt.Errorf("cannot create checkpoint (use --resume for an existing fast.4 file): %w", err)
		}
		f.existing = true
	} else {
		if err := f.replace(data); err != nil {
			return err
		}
	}
	f.hash = sha256.Sum256(data)
	return nil
}
func (f *checkpoint) replace(data []byte) error {
	dir := filepath.Dir(f.path)
	temp, err := os.CreateTemp(dir, ".wg-vanity-*.tmp")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	old, err := f.read()
	if err != nil {
		return err
	}
	if sha256.Sum256(old) != f.hash {
		return errors.New("checkpoint changed outside this process, stopped without overwriting it")
	}
	for i := 0; ; i++ {
		err = os.Rename(name, f.path)
		if err == nil || runtime.GOOS != "windows" || i >= 10 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err == nil && runtime.GOOS != "windows" {
		if d, e := os.Open(dir); e == nil {
			_ = d.Sync()
			_ = d.Close()
		}
	}
	return err
}
