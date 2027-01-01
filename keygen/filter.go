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
}
