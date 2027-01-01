package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/axllent/wireguard-vanity-keygen/keygen"
)

type target struct {
	name    string
	counter *keygen.AtomicCounter
	matches func(string) bool
}

func normalize(word string, exact bool) string {
	if exact {
		return word
	}
	return strings.ToLower(word)
}

func compileRegex(word string, exact bool) (*regexp.Regexp, error) {
	if msg := keygen.IsValidRegex(word); msg != "" {
		return nil, fmt.Errorf("%s", msg)
	}
	expr := strings.TrimSuffix(strings.TrimPrefix(word, ".*"), ".*")
	if !exact && !strings.HasPrefix(expr, "(?i)") {
		expr = "(?i)" + expr
	}
	return regexp.Compile(expr)
}

// A checkpoint stores concrete targets in this order. A resumed search uses
// the same parser as a fresh search, without repeating expansion.
func configure(c *keygen.Cruncher, args []string, expand bool) ([]target, error) {
	var targets []target
	addPrefix := func(word string) error {
		if word == "" || !keygen.IsValidSearch(word) {
			return fmt.Errorf("invalid prefix %q", word)
		}
		prefix := normalize(word, c.CaseSensitive)
		if _, ok := c.WordMap[prefix]; ok {
			return nil
		}
		if expand && (len(targets) >= maxTargets || len(prefix) > maxPrefix) {
			return fmt.Errorf("--expand accepts up to %d prefixes of up to %d characters", maxTargets, maxPrefix)
		}
		counter := &keygen.AtomicCounter{Value: int64(c.LimitResults)}
		c.WordMap[prefix] = counter
		targets = append(targets, target{word, counter, func(pub string) bool { return strings.HasPrefix(pub, prefix) }})
		return nil
	}
	for _, arg := range args {
		word := strings.Trim(arg, " ")
		if !keygen.IsRegex(word) {
			if err := addPrefix(word); err != nil {
				return nil, err
			}
		} else if expand {
			words, err := expandPrefix(word, c.CaseSensitive)
			if err != nil {
				return nil, fmt.Errorf("--expand %q: %w", word, err)
			}
			for _, w := range words {
				if err := addPrefix(w); err != nil {
					return nil, err
				}
			}
		} else {
			re, err := compileRegex(word, c.CaseSensitive)
			if err != nil {
				return nil, err
			}
			counter := &keygen.AtomicCounter{Value: int64(c.LimitResults)}
			c.RegexpMap[re] = counter
			targets = append(targets, target{word, counter, re.MatchString})
		}
	}
	return targets, nil
}
