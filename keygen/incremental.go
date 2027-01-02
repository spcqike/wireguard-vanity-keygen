// Adapted from axllent/wireguard-vanity-keygen v1.1.0 (846a5c9), MIT. See LICENSE.
package keygen

import (
	"encoding/binary"
	"math/bits"
	"strings"
	"sync"

	"filippo.io/edwards25519"
	"filippo.io/edwards25519/field"
	fp "github.com/cloudflare/circl/math/fp25519"
)

const (
	// walkerStep is the difference between consecutive private keys. Clamped private
	// keys are always a multiple of 8, so this is the smallest valid step.
	walkerStep = 8

	// maxKeyChars is the length of a base64-encoded key
	maxKeyChars = (KeySize + 2) / 3 * 4

	// maxFilterChars is the number of leading base64 characters held in 64 bits
	maxFilterChars = 10

	base64Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
)

// montgomeryA is the curve constant in v^2 = u^3 + A*u^2 + u
var montgomeryA = fp.Elt(smallElement(486662).Bytes())

// sqrtMinusAPlus2 is used to convert Edwards points to Montgomery points
var sqrtMinusAPlus2 = func() *field.Element {
	e := smallElement(486664)
	root, ok := new(field.Element).SqrtRatio(e.Negate(e), new(field.Element).One())
	if ok != 1 {
		panic("-(A+2) must be a square")
	}
	return root
}()

func smallElement(n uint64) *field.Element {
	var b [32]byte
	binary.LittleEndian.PutUint64(b[:], n)
	e, err := new(field.Element).SetBytes(b[:])
	if err != nil {
		panic(err)
	}
	return e
}

// montgomeryPoint is a point in affine Montgomery coordinates.
// The encoded u-coordinate is the X25519 public key.
type montgomeryPoint struct {
	u, v fp.Elt
}

// conversion holds the inputs for the existing coordinate conversion.
// Separate the division so public table entries can share an inversion.
type conversion struct {
	x, z, sum, denominator field.Element
}

func (c *conversion) prepare(p *edwards25519.Point) {
	x, y, z, _ := p.ExtendedCoordinates()
	c.x, c.z = *x, *z
	c.sum.Add(z, y)
	c.denominator.Subtract(z, y)
	c.denominator.Multiply(&c.denominator, x)
}

// The caller supplies 1 / (X * (Z-Y)). The input must not be the identity.
func (c *conversion) finish(m *montgomeryPoint, inverse *field.Element) {
	var scale, u, v field.Element
	scale.Multiply(inverse, &c.sum)
	u.Multiply(&scale, &c.x)
	v.Multiply(&scale, &c.z)
	v.Multiply(&v, sqrtMinusAPlus2)
	m.u, m.v = fp.Elt(u.Bytes()), fp.Elt(v.Bytes())
}

func (m *montgomeryPoint) set(p *edwards25519.Point) {
	var c conversion
	c.prepare(p)
	c.finish(m, new(field.Element).Invert(&c.denominator))
}

// Each supported block size has its own immutable table, shared by workers.
var tables [13]struct {
	once   sync.Once
	points []montgomeryPoint
}

func walkerOffsets(size int) []montgomeryPoint {
	if size != 32 && !ValidBlock(size) {
		panic("invalid walker size")
	}
	t := &tables[bits.TrailingZeros(uint(size))]
	t.once.Do(func() { t.points = buildOffsets(size) })
	return t.points
}
func buildOffsets(walkerBatchSize int) []montgomeryPoint {
	walkerPairs := walkerBatchSize / 2
	offsets := make([]montgomeryPoint, walkerPairs+1)
	step := edwards25519.NewGeneratorPoint()
	step.MultByCofactor(step) // the cofactor is 8, the same as walkerStep

	// Only fixed public offsets enter this scratch buffer. Use the same
	// batch inversion as fill, in small chunks so startup memory is bounded.
	var chunk [64]struct {
		conversion
		product field.Element
	}
	p := edwards25519.NewIdentityPoint()
	for start := 0; start < walkerPairs; start += len(chunk) {
		group := chunk[:min(len(chunk), walkerPairs-start)]
		product := new(field.Element).One()
		for i := range group {
			p.Add(p, step)
			entry := &group[i]
			entry.prepare(p)
			entry.product = *product
			product.Multiply(product, &entry.denominator)
		}
		product.Invert(product)
		for i := len(group) - 1; i >= 0; i-- {
			entry := &group[i]
			var inverse field.Element
			inverse.Multiply(product, &entry.product)
			entry.finish(&offsets[start+i], &inverse)
			product.Multiply(product, &entry.denominator)
		}
	}
	// All supported blocks are even. The final entry advances one block.
	p.Add(p, p)
	offsets[walkerPairs].set(p)
	return offsets
}

// keyWalker generates consecutive key pairs from a random starting point, without a
// scalar multiplication per key.
//
// Keys from the same starting point are related: knowing one private key makes it easy
// to find the others. reset must be called after every key that is given to the user.
type keyWalker struct {
	groups     *groupFilter
	vector     *vectorState
	wide       *wideState
	batchStart PrivateKey      // private key of public[0]
	next       PrivateKey      // batchStart of the next batch
	centre     montgomeryPoint // public key of the centre of the next batch
	offsets    []montgomeryPoint

	public []Key

	diffs, products []fp.Elt
}

// newKeyWalker returns a keyWalker with a random starting point
func newKeyWalker(size int) *keyWalker {
	return makeKeyWalker(size, Options{})
}

func makeKeyWalker(size int, o Options) *keyWalker {
	w := allocateWalker(size)
	if !o.Scalar {
		w.initVector(o.Fast11)
	}
	w.reset()
	return w
}

func allocateWalker(size int) *keyWalker {
	offsets := walkerOffsets(size)
	return &keyWalker{
		offsets:  offsets,
		public:   make([]Key, size),
		diffs:    make([]fp.Elt, len(offsets)),
		products: make([]fp.Elt, len(offsets)),
	}
}

// reset moves the walker to a new random starting point
func (w *keyWalker) reset() {
	k, err := newPrivateKey()
	if err != nil {
		panic(err)
	}
	w.seek(k)
}

// seek moves the walker to the given (clamped) private key
func (w *keyWalker) seek(k PrivateKey) {
	centre := k.add(uint64(len(w.public)/2) * walkerStep)
	s, err := edwards25519.NewScalar().SetBytesWithClamping(centre[:])
	if err != nil {
		panic("invalid private key: " + err.Error())
	}
	w.next = k
	w.centre.set(new(edwards25519.Point).ScalarBaseMult(s))
}

// fill calculates the next batch of public keys. For filtered searches,
// only marked groups and the scalar output slots may be read.
//
// The batch is made of the centre C, and C+P and C-P for each offset P:
//
//	slope = (±Pv - Cv) / (Pu - Cu)
//	u     = slope^2 - A - Cu - Pu
//
// The divisor is the same for both, and Montgomery's trick replaces all of the
// divisions with a single inversion, plus three multiplications per divisor.
//
// A divisor is only zero if C is ±P. That requires the sum or difference of their
// private keys, which are multiples of 8, to be a multiple of 8 times the order of B.
// That is more than 2^255 + 2^127, so it is not possible for valid private keys.
func (w *keyWalker) fill() {
	walkerBatchSize := len(w.public)
	walkerPairs := walkerBatchSize / 2
	// Never use a batch crossing the clamped scalar range.
	for w.next.add(uint64(walkerBatchSize-1) * walkerStep)[31]&192 != 64 {
		w.reset()
	}
	w.batchStart = w.next
	w.next = w.batchStart.add(uint64(walkerBatchSize) * walkerStep)

	c := w.centre
	inv := new(fp.Elt)
	w.startProducts(inv, &c.u)
	fp.Inv(inv, inv)

	var divisor, slope, u, sumA, sumAP, minusV fp.Elt
	fp.Add(&sumA, &c.u, &montgomeryA)
	fp.Neg(&minusV, &c.v)

	// invert sets divisor to 1 / diffs[i], and must be called from the last to the first
	invert := func(i int) {
		fp.Mul(&divisor, inv, &w.products[i])
		fp.Mul(inv, inv, &w.diffs[i])
	}

	// the centre of the next batch also needs the v-coordinate
	p := &w.offsets[walkerPairs]
	invert(walkerPairs)
	fp.Add(&slope, &p.v, &minusV)
	fp.Mul(&slope, &slope, &divisor)
	fp.Sqr(&w.centre.u, &slope)
	fp.Sub(&w.centre.u, &w.centre.u, &sumA)
	fp.Sub(&w.centre.u, &w.centre.u, &p.u)
	fp.Sub(&w.centre.v, &c.u, &w.centre.u)
	fp.Mul(&w.centre.v, &w.centre.v, &slope)
	fp.Sub(&w.centre.v, &w.centre.v, &c.v)

	// Internal results may be non-canonical. Reduce each public value
	// before using its bytes for either prefix filtering or output.
	fp.Modp(&c.u)
	w.public[walkerPairs] = Key(c.u)
	// Only the first key lacks a positive counterpart.
	i := walkerPairs - 1
	p = &w.offsets[i]
	invert(i)
	fp.Add(&sumAP, &sumA, &p.u)
	fp.Sub(&slope, &minusV, &p.v)
	fp.Mul(&slope, &slope, &divisor)
	fp.Sqr(&u, &slope)
	fp.Sub(&u, &u, &sumAP)
	fp.Modp(&u)
	w.public[0] = Key(u)

	w.finishPairs(inv, &sumA, &minusV)
}

// Portable equivalent of the forward pass in pairs_amd64.s.
func (w *keyWalker) startProductsGo(inv, cu *fp.Elt) {
	fp.SetOne(inv)
	for i := range w.offsets {
		fp.Sub(&w.diffs[i], &w.offsets[i].u, cu)
		w.products[i] = *inv
		fp.Mul(inv, inv, &w.diffs[i])
	}
}

// Reference path for all architectures. The centre, the advance to the next
// block and the single unpaired key are already handled by fill.
func (w *keyWalker) finishPairsGo(inv, sumA, minusV *fp.Elt) {
	w.finishTail(inv, sumA, minusV, 0)
}

// finishTail handles the scalar pairs left after complete vector groups.
func (w *keyWalker) finishTail(inv, sumA, minusV *fp.Elt, first int) {
	mid := len(w.public) / 2
	var divisor, sumAP, slope, u fp.Elt
	for i := mid - 2; i >= first; i-- {
		p := &w.offsets[i]
		fp.Mul(&divisor, inv, &w.products[i])
		fp.Mul(inv, inv, &w.diffs[i])
		fp.Add(&sumAP, sumA, &p.u)

		fp.Add(&slope, minusV, &p.v)
		fp.Mul(&slope, &slope, &divisor)
		fp.Sqr(&u, &slope)
		fp.Sub(&u, &u, &sumAP)
		fp.Modp(&u)
		w.public[mid+1+i] = Key(u)

		fp.Sub(&slope, minusV, &p.v)
		fp.Mul(&slope, &slope, &divisor)
		fp.Sqr(&u, &slope)
		fp.Sub(&u, &u, &sumAP)
		fp.Modp(&u)
		w.public[mid-1-i] = Key(u)
	}
}

// private returns the private key for public[i]
func (w *keyWalker) private(i int) PrivateKey {
	return w.batchStart.add(uint64(i) * walkerStep)
}

// add returns the private key plus n, as a 256-bit little-endian integer.
func (k PrivateKey) add(n uint64) PrivateKey {
	carry := n
	for i := 0; i < KeySize; i += 8 {
		var sum uint64
		sum, carry = bits.Add64(binary.LittleEndian.Uint64(k[i:]), carry, 0)
		binary.LittleEndian.PutUint64(k[i:], sum)
	}
	return k
}

// prefixFilter tests the leading bits of a public key, which avoids having to
// base64-encode every key. It has a bitmask of the allowed base64 values for each
// leading character, up to maxFilterChars.
type prefixFilter []uint64

const anyBase64Char = ^uint64(0)

// base64Mask returns the mask of the values for which the alphabet character is allowed
func base64Mask(alphabet string, allowed func(c rune) bool) uint64 {
	var mask uint64
	for v, c := range alphabet {
		if allowed(c) {
			mask |= 1 << v
		}
	}
	return mask
}

// mayMatch returns whether a key starting with the given 64 bits (big-endian) is allowed
func (f prefixFilter) mayMatch(prefix uint64) bool {
	for _, mask := range f {
		if mask>>(prefix>>58)&1 == 0 {
			return false
		}
		prefix <<= 6
	}
	return true
}

// wordMatcher tests public keys against a word. The filter only covers the first
// maxFilterChars characters.
type wordMatcher struct {
	word    string
	counter *AtomicCounter
	prefixFilter
}

func newWordMatcher(word string, counter *AtomicCounter, caseSensitive bool) wordMatcher {
	alphabet := base64Alphabet
	if !caseSensitive {
		word = strings.ToLower(word)
		alphabet = strings.ToLower(alphabet)
	}

	m := wordMatcher{word: word, counter: counter}
	for i := 0; i < len(word) && i < maxFilterChars; i++ {
		m.prefixFilter = append(m.prefixFilter, base64Mask(alphabet, func(c rune) bool {
			return c == rune(word[i])
		}))
	}
	return m
}
