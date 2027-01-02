package keygen

import (
	"bytes"
	"crypto/ecdh"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"strings"
)

const blockSize = 4096
const DefaultBlock = 1024

func ValidBlock(n int) bool {
	return n >= 64 && n <= blockSize && n&(n-1) == 0
}

func verified(k PrivateKey, pub Key) Pair {
	ref, err := ecdh.X25519().NewPrivateKey(k[:])
	if err != nil || subtle.ConstantTimeCompare(ref.PublicKey().Bytes(), pub[:]) != 1 {
		panic("X25519 verification failed, no result released")
	}
	return Pair{Private: k.String(), Public: pub.String()}
}

type search struct {
	firstPair *[4096]bool
	last      *AtomicCounter
	filter    prefixFilter
	offset    int // byte offset of the aligned Base64 filter window
	walker    *keyWalker
	words     map[string]*AtomicCounter
	regexes   []regexMatcher
	c         *Cruncher
	size      int
	lengths   []int
	prefix    string
	only      *AtomicCounter
}

func (c *Cruncher) search() *search {
	s := &search{c: c, size: DefaultBlock, words: c.WordMap}
	if !c.CaseSensitive {
		for w := range s.words {
			if strings.ToLower(w) != w {
				s.words = make(map[string]*AtomicCounter, len(c.WordMap))
				for word, a := range c.WordMap {
					s.words[strings.ToLower(word)] = a
				}
				break
			}
		}
	}
	if len(s.words) == 1 && len(c.RegexpMap) == 0 {
		for w, counter := range s.words {
			s.prefix, s.only = w, counter
		}
		if len(s.prefix) <= 1 {
			s.size = 32
		} else if len(s.prefix) == 2 {
			s.size = 256
		}
	}
	if ValidBlock(c.BlockSize) {
		s.size = c.BlockSize
	}
	// Index by prefix length, so many alternatives need only one map
	// lookup per distinct length. Prefer longer overlapping targets.
	if s.only == nil {
		var used [45]bool
		for w := range s.words {
			if len(w) <= 44 {
				used[len(w)] = true
			}
		}
		for n := 44; n >= 0; n-- {
			if used[n] {
				s.lengths = append(s.lengths, n)
			}
		}
	}
	s.compilePrefix()
	// The old paths keep the original filter for direct comparisons.
	if !c.Fast11 && !c.Scalar && s.size >= 512 && s.offset == 0 && len(s.filter) >= 2 &&
		s.filter[0]&s.filter[1] != anyBase64Char {
		s.firstPair = firstTwo(s.filter[0], s.filter[1])
	}
	return s
}

// Backend describes the effective CPU path for this search and block size.
func (c *Cruncher) Backend() string { return backend(c.search().size, c.Options) }

func (s *search) active() bool {
	if s.only != nil {
		return s.only.Get() > 0
	}
	for _, a := range s.words {
		if a.Get() > 0 {
			return true
		}
	}
	for _, a := range s.c.RegexpMap {
		if a.Get() > 0 {
			return true
		}
	}
	return false
}

// Encoded keys contain only ASCII. Avoid a conditional branch per letter
// when a broad expression requires the entire key to be encoded.
var lowerASCII = func() (table [256]byte) {
	for i := range table {
		table[i] = byte(i)
		if i >= 'A' && i <= 'Z' {
			table[i] += 'a' - 'A'
		}
	}
	return table
}()

func (s *search) match(pub Key) *AtomicCounter {
	var buf [44]byte
	n := len(pub)
	if s.only != nil {
		n = min(n, 3*((len(s.prefix)+3)/4))
	} else if len(s.c.RegexpMap) == 0 && len(s.lengths) > 0 {
		n = min(n, 3*((s.lengths[0]+3)/4))
	}
	encoded := buf[:base64.StdEncoding.EncodedLen(n)]
	base64.StdEncoding.Encode(encoded, pub[:n])
	if !s.c.CaseSensitive {
		for i, b := range encoded {
			encoded[i] = lowerASCII[b]
		}
	}
	if s.only != nil {
		if strings.HasPrefix(string(encoded), s.prefix) {
			return s.only
		}
		return nil
	}
	for _, length := range s.lengths {
		if a := s.words[string(encoded[:length])]; a != nil && a.Get() > 0 {
			return a
		}
	}
	for _, m := range s.regexes {
		if m.counter.Get() <= 0 {
			continue
		}
		// LiteralPrefix is mandatory even for an unanchored match.
		// Confirm every possible hit against the original expression.
		if len(m.literal) != 0 {
			if !bytes.Contains(encoded, m.literal) {
				continue
			}
		} else if m.fast != m.regex && !m.fast.Match(encoded) {
			continue
		}
		if m.regex.Match(encoded) {
			return m.counter
		}
	}
	return nil
}

func (s *search) candidate(pub *Key) bool {
	return s.filter.mayMatch(binary.BigEndian.Uint64(pub[s.offset:]))
}

// Count only candidates actually compared. Drop unused neighbours even
// when another worker has already claimed the last result for this pattern.
func (s *search) run(n int, cb func(Pair)) int {
	if s.walker == nil || len(s.walker.public) != n {
		s.walker = makeKeyWalker(n, s.c.Options)
		if s.firstPair != nil && (s.walker.vector != nil || s.walker.wide != nil) {
			s.walker.groups = newGroupFilter(s.filter)
		}
	}
	w := s.walker
	if w.groups != nil {
		clear(w.groups.live[:])
	}
	w.fill()
	if w.groups != nil {
		width := 4
		if w.wide != nil {
			width = 8
		}
		return s.groups(n, width, cb)
	}
	if examined := s.scan(0, n, cb); examined != 0 {
		return examined
	}
	return n
}

// scan returns the number of attempts through the first match, or zero.
func (s *search) scan(start, stop int, cb func(Pair)) int {
	w := s.walker
	for i := start; i < stop; i++ {
		pub := &w.public[i]
		if s.firstPair != nil && !s.firstPair[binary.BigEndian.Uint16(pub[:2])>>4] {
			continue
		}
		if !s.candidate(pub) {
			continue
		}
		if counter := s.match(*pub); counter != nil {
			if counter.Dec() >= 0 {
				pair := verified(w.private(i), *pub)
				// Discard the whole sequence before any result leaves this worker.
				w.reset()
				s.last = counter
				cb(pair)
			}
			return i + 1
		}
	}
	return 0
}
