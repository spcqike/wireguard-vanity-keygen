package keygen

import (
	"crypto/ecdh"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"math/bits"
	"strings"

	ed "filippo.io/edwards25519"
	"filippo.io/edwards25519/field"
)

const blockSize = 4096
const DefaultBlock = 1024

func ValidBlock(n int) bool {
	return n >= 64 && n <= blockSize && n&(n-1) == 0
}

var step = new(ed.Point).MultByCofactor(ed.NewGeneratorPoint())

// Every block starts independently. Never expose multiple results from a block.
type block struct {
	numerator, denominator [blockSize]field.Element
}

func (k PrivateKey) offset(i int) PrivateKey {
	carry := uint64(0)
	delta := uint64(i) * 8
	for j := 0; j < 32; j += 8 {
		v, c := bits.Add64(binary.LittleEndian.Uint64(k[j:]), delta, carry)
		binary.LittleEndian.PutUint64(k[j:], v)
		delta, carry = 0, c
	}
	return k
}

func fresh(n int) PrivateKey {
	for {
		k, err := newPrivateKey()
		if err != nil {
			panic(err)
		}
		if k.offset(n - 1)[31]&192 == 64 {
			return k
		}
	}
}

// RFC 7748 u=(Z+Y)/(Z-Y). Store each numerator times the product of
// preceding denominators. The backwards pass then needs just one inversion.
func (b *block) prepare(k PrivateKey, n int) field.Element {
	scalar, err := new(ed.Scalar).SetBytesWithClamping(k[:])
	if err != nil {
		panic(err)
	}
	point := new(ed.Point).ScalarBaseMult(scalar)
	var product field.Element
	product.One()
	for i := 0; i < n; i++ {
		_, y, z, _ := point.ExtendedCoordinates()
		b.numerator[i].Add(z, y).Multiply(&b.numerator[i], &product)
		b.denominator[i].Subtract(z, y)
		product.Multiply(&product, &b.denominator[i])
		if i+1 < n {
			point.Add(point, step)
		}
	}
	return *product.Invert(&product)
}

func (b *block) public(i int, inv *field.Element) Key {
	var u field.Element
	u.Multiply(&b.numerator[i], inv)
	inv.Multiply(inv, &b.denominator[i])
	return Key(u.Bytes())
}

func verified(k PrivateKey, pub Key) Pair {
	ref, err := ecdh.X25519().NewPrivateKey(k[:])
	if err != nil || subtle.ConstantTimeCompare(ref.PublicKey().Bytes(), pub[:]) != 1 {
		panic("X25519 verification failed, no result released")
	}
	return Pair{Private: k.String(), Public: pub.String()}
}

type search struct {
	last *AtomicCounter
	mask uint64
	block
	c       *Cruncher
	size    int
	lengths []int
	prefix  string
	only    *AtomicCounter
}

func (c *Cruncher) search() *search {
	s := &search{c: c, size: DefaultBlock}
	if len(c.WordMap) == 1 && len(c.RegexpMap) == 0 {
		for w, counter := range c.WordMap {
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
		for w := range c.WordMap {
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
	return s
}

func (s *search) active() bool {
	if s.only != nil {
		return s.only.Get() > 0
	}
	for _, a := range s.c.WordMap {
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
			if b >= 'A' && b <= 'Z' {
				encoded[i] = b + 32
			}
		}
	}
	if s.only != nil {
		if strings.HasPrefix(string(encoded), s.prefix) {
			return s.only
		}
		return nil
	}
	for _, length := range s.lengths {
		if a := s.c.WordMap[string(encoded[:length])]; a != nil && a.Get() > 0 {
			return a
		}
	}
	for re, a := range s.c.RegexpMap {
		if a.Get() > 0 && re.Match(encoded) {
			return a
		}
	}
	return nil
}

// Count only candidates actually compared. Drop unused neighbours even
// when another worker has already claimed the last result for this pattern.
func (s *search) run(n int, cb func(Pair)) int {
	k := fresh(n)
	inv := s.prepare(k, n)
	for i := n - 1; i >= 0; i-- {
		pub := s.public(i, &inv)
		if s.mask != 0 && s.mask>>(pub[0]>>2)&1 == 0 {
			continue
		}
		if counter := s.match(pub); counter != nil {
			if counter.Dec() >= 0 {
				s.last = counter
				cb(verified(k.offset(i), pub))
			}
			return n - i
		}
	}
	return n
}
