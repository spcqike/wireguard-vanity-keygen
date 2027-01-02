package keygen

import "math/bits"

// groupFilter selects SIMD groups to serialize. Bits 512 +/- i refer to
// the i-th group on either side of the centre. The scalar tail and the
// centre are always present. Groups with cleared bits have stale bytes.
type groupFilter struct {
	low, high    [8]uint32
	shifts, ones [4]uint64
	live         [17]uint64
}

// Compile a conservative test on the first two bytes. Each byte spans
// parts of two Base64 symbols. Check them independently. A pending
// reduction can add 19 to the low byte, and thus 0 or 1 to the next.
func newGroupFilter(f prefixFilter) *groupFilter {
	if len(f) < 2 {
		return nil
	}
	g := new(groupFilter)
	for i := range g.ones {
		g.shifts[i] = 31
		g.ones[i] = 1
	}
	third := uint64(anyBase64Char)
	if len(f) > 2 {
		third = f[2]
	}
	allow := func(table *[8]uint32, v byte) { table[v>>5] |= 1 << (v & 31) }
	for v := 0; v < 4096; v++ {
		a, b := v>>6, v&63
		if (f[0]>>a)&(f[1]>>b)&1 != 0 {
			x := byte(v >> 4)
			allow(&g.low, x)
			allow(&g.low, x-19)
		}
		if (f[1]>>a)&(third>>b)&1 != 0 {
			x := byte(v >> 2)
			allow(&g.high, x)
			allow(&g.high, x-1)
		}
	}
	var lo, hi int
	for i := range g.low {
		lo += bits.OnesCount32(g.low[i])
		hi += bits.OnesCount32(g.high[i])
	}
	// Skip the extra work if over 1/16 of all byte pairs pass.
	if lo*hi > 4096 {
		return nil
	}
	return g
}

// Scan in private-key order. Index 512 represents the centre, the
// endpoints represent scalar tails (only the left one includes key 0).
func (s *search) groups(n, width int, cb func(Pair)) int {
	g := s.walker.groups
	mid := n / 2
	edge := mid / width
	g.live[8] |= 1
	g.live[(512-edge)/64] |= 1 << ((512 - edge) % 64)
	g.live[(512+edge)/64] |= 1 << ((512 + edge) % 64)
	for i, b := range g.live {
		for b != 0 {
			k := 64*i + bits.TrailingZeros64(b) - 512
			b &= b - 1
			start, stop := mid, mid+1
			if k < 0 {
				start = mid + k*width
				stop = start + width
			} else if k > 0 {
				start = mid + 1 + (k-1)*width
				stop = min(n, start+width)
			}
			if hit := s.scan(start, stop, cb); hit != 0 {
				return hit
			}
		}
	}
	return n
}
