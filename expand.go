package main

import (
	"fmt"
	"regexp/syntax"
	"strings"
)

const maxTargets = 4096
const maxPrefix = 42 // Last Base64 symbol before padding has restricted values.
const base64Chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// Parse with Go's regex grammar. Only enumerate a finite set of literal
// prefixes. Never silently turn a substring or suffix search into a prefix.
func expandPrefix(expr string, exact bool) ([]string, error) {
	if len(expr) > 8192 {
		return nil, fmt.Errorf("expression too long")
	}
	re, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return nil, err
	}
	if re.Op != syntax.OpConcat || len(re.Sub) < 2 || re.Sub[0].Op != syntax.OpBeginText {
		return nil, fmt.Errorf("expected a prefix anchored with ^, group alternatives as ^(a|b)")
	}
	re.Sub = re.Sub[1:]
	// Bound intermediate work as well as output, including duplicate branches.
	budget := 1 << 20
	var walk func(*syntax.Regexp, []string) ([]string, error)
	walk = func(node *syntax.Regexp, in []string) ([]string, error) {
		budget -= len(in)
		if budget < 0 {
			return nil, fmt.Errorf("expansion too complex")
		}
		var out []string
		seen := map[string]bool{}
		add := func(w string) error {
			if len(w) > maxPrefix {
				return fmt.Errorf("prefix exceeds %d characters", maxPrefix)
			}
			key := normalize(w, exact)
			if !seen[key] {
				if len(out) == maxTargets {
					return fmt.Errorf("more than %d prefixes", maxTargets)
				}
				seen[key] = true
				out = append(out, w)
			}
			return nil
		}
		switch node.Op {
		case syntax.OpEmptyMatch:
			return in, nil
		case syntax.OpCapture:
			return walk(node.Sub[0], in)
		case syntax.OpConcat:
			for _, child := range node.Sub {
				next, e := walk(child, in)
				if e != nil {
					return nil, e
				}
				in = next
			}
			return in, nil
		case syntax.OpAlternate:
			for _, child := range node.Sub {
				values, e := walk(child, in)
				if e != nil {
					return nil, e
				}
				for _, w := range values {
					if e = add(w); e != nil {
						return nil, e
					}
				}
			}
		case syntax.OpCharClass, syntax.OpLiteral:
			if node.Flags&syntax.FoldCase != 0 {
				return nil, fmt.Errorf("use -c for case control instead of inline flags")
			}
			var choices []string
			if node.Op == syntax.OpLiteral {
				choices = []string{string(node.Rune)}
			} else {
				for i := 0; i < len(node.Rune); i += 2 {
					if node.Rune[i+1] > 127 {
						return nil, fmt.Errorf("only positive Base64 classes are supported")
					}
					for ch := node.Rune[i]; ch <= node.Rune[i+1]; ch++ {
						choices = append(choices, string(ch))
					}
				}
			}
			for _, part := range choices {
				if strings.Trim(part, base64Chars) != "" {
					return nil, fmt.Errorf("only Base64 prefix characters are supported")
				}
			}
			for _, w := range in {
				for _, part := range choices {
					if e := add(w + part); e != nil {
						return nil, e
					}
				}
			}
		case syntax.OpQuest, syntax.OpRepeat:
			lo, hi := node.Min, node.Max
			if node.Op == syntax.OpQuest {
				lo, hi = 0, 1
			}
			if hi < 0 || hi > maxPrefix {
				return nil, fmt.Errorf("repetition must be bounded by %d", maxPrefix)
			}
			for i := 0; i <= hi; i++ {
				if i >= lo {
					for _, w := range in {
						if e := add(w); e != nil {
							return nil, e
						}
					}
				}
				if i < hi {
					next, e := walk(node.Sub[0], in)
					if e != nil {
						return nil, e
					}
					in = next
				}
			}
		default:
			return nil, fmt.Errorf("unsupported %s in prefix expansion", node.Op)
		}
		return out, nil
	}
	words, err := walk(re, []string{""})
	if err != nil {
		return nil, err
	}
	if len(words) == 0 {
		return nil, fmt.Errorf("no prefixes")
	}
	for _, w := range words {
		if w == "" {
			return nil, fmt.Errorf("expression permits an empty prefix")
		}
	}
	return words, nil
}
