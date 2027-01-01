package keygen

// Union the per-position masks, keeping only positions present in every
// target. This conservative test may admit extra keys. Always check the
// complete prefix or regex before claiming a hit.
func (s *search) compilePrefix() {
	first := true
	merge := func(f prefixFilter) {
		if first {
			s.filter = append(prefixFilter(nil), f...)
			first = false
			return
		}
		s.filter = s.filter[:min(len(s.filter), len(f))]
		for i := range s.filter {
			s.filter[i] |= f[i]
		}
	}
	for w, a := range s.words {
		if a.Get() > 0 {
			merge(newWordMatcher(w, a, s.c.CaseSensitive).prefixFilter)
		}
	}
	for r, a := range s.c.RegexpMap {
		if a.Get() <= 0 {
			continue
		}
		m := newRegexMatcher(r, a, s.c.CaseSensitive)
		s.regexes = append(s.regexes, m)
		merge(m.prefixFilter)
	}

	// Four Base64 symbols occupy three bytes. Skip complete wildcard
	// groups, leaving at least eight bytes for the unaligned uint64 load.
	// The full expression still checks any remaining symbols and padding.
	for len(s.filter) >= 4 && s.offset+3 <= KeySize-8 &&
		s.filter[0]&s.filter[1]&s.filter[2]&s.filter[3] == anyBase64Char {
		s.filter = s.filter[4:]
		s.offset += 3
	}
	s.filter = s.filter[:min(len(s.filter), maxFilterChars)]
}
