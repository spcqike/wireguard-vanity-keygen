package keygen

import "strings"

const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// A conservative first-character filter for ASCII prefixes and anchored
// alternatives. All possible matches still use the original matcher.
func (s *search) compilePrefix() {
	var mask uint64
	mark := func(w string) bool {
		if w == "" || strings.Trim(w, alphabet) != "" {
			return false
		}
		for i := range alphabet {
			if w[0] == alphabet[i] || (!s.c.CaseSensitive && strings.EqualFold(w[:1], alphabet[i:i+1])) {
				mask |= 1 << i
			}
		}
		return true
	}
	for w := range s.c.WordMap {
		if !mark(w) {
			return
		}
	}
	for r := range s.c.RegexpMap {
		expr := r.String()
		if !s.c.CaseSensitive {
			if !strings.HasPrefix(expr, "(?i)") {
				return
			}
			expr = expr[4:]
		}
		if !strings.HasPrefix(expr, "^(") || !strings.HasSuffix(expr, ")") {
			return
		}
		for _, w := range strings.Split(expr[2:len(expr)-1], "|") {
			if !mark(w) {
				return
			}
		}
	}
	s.mask = mask
}
