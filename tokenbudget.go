// Package tokenbudget counts tokens in mixed Chinese/English/emoji text and
// truncates text to a token budget without ever splitting an indivisible unit.
//
// The token rules implemented here are a business specification, not an
// estimate. See README.md for the rule set and its rationale.
package tokenbudget

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// ErrNegativeBudget is returned by Head and Tail when the budget is negative.
var ErrNegativeBudget = errors.New("tokenbudget: negative budget")

// Result is the outcome of a budgeted truncation.
//
// Text is always a contiguous byte slice of the input. Tokens is Count(Text),
// and Cut reports whether the text had to be shortened.
type Result struct {
	Text   string
	Tokens int
	Cut    bool
}

// Count returns the number of tokens in text according to the package rules.
func Count(text string) int {
	total := 0
	for _, u := range segment(text) {
		total += u.cost
	}
	return total
}

// Head returns the longest prefix of text whose token count does not exceed
// budget. Trailing whitespace is removed from a truncated result.
func Head(text string, budget int) (Result, error) {
	if budget < 0 {
		return Result{}, ErrNegativeBudget
	}

	units := segment(text)
	total := 0
	for _, u := range units {
		total += u.cost
	}
	if total <= budget {
		return Result{Text: text, Tokens: total, Cut: false}, nil
	}

	used := 0
	end := 0 // end of the last non-whitespace chunk included
	for _, u := range units {
		if u.cost <= budget-used {
			used += u.cost
			if u.kind != kindSpace {
				end = u.end
			}
			continue
		}
		if u.kind == kindAlnum {
			// The string may be split between base characters; the prefix is
			// recounted on its own length, ceil(k/4).
			k := (budget - used) * 4
			if n := len(u.bases); k > n {
				k = n
			}
			if k > 0 {
				used += ceilDiv4(k)
				end = u.endAfterK(k)
			}
		}
		break
	}

	out := text[:end]
	return Result{Text: out, Tokens: Count(out), Cut: true}, nil
}

// Tail returns the longest suffix of text whose token count does not exceed
// budget. Leading whitespace is removed from a truncated result.
func Tail(text string, budget int) (Result, error) {
	if budget < 0 {
		return Result{}, ErrNegativeBudget
	}

	units := segment(text)
	total := 0
	for _, u := range units {
		total += u.cost
	}
	if total <= budget {
		return Result{Text: text, Tokens: total, Cut: false}, nil
	}

	used := 0
	start := len(text) // start of the last non-whitespace chunk included
	for i := len(units) - 1; i >= 0; i-- {
		u := units[i]
		if u.cost <= budget-used {
			used += u.cost
			if u.kind != kindSpace {
				start = u.start
			}
			continue
		}
		if u.kind == kindAlnum {
			// The suffix of a string is recounted on its own length.
			k := (budget - used) * 4
			if n := len(u.bases); k > n {
				k = n
			}
			if k > 0 {
				used += ceilDiv4(k)
				start = u.startForTrailingK(k)
			}
		}
		break
	}

	out := text[start:]
	return Result{Text: out, Tokens: Count(out), Cut: true}, nil
}

// ---------------------------------------------------------------------------
// Segmentation
// ---------------------------------------------------------------------------

type unitKind uint8

const (
	kindAlnum  unitKind = iota // ASCII letter/digit run
	kindEmoji                  // emoji unit, always 2 tokens
	kindSpace                  // whitespace unit, 0 tokens
	kindSingle                 // every other single character, 1 token
)

// unit is one indivisible piece of the input. Alphanumeric runs are the one
// kind that may be cut between base characters.
type unit struct {
	start, end int
	kind       unitKind
	cost       int
	bases      []int // byte offset of each ASCII base character; kindAlnum only
}

func (u unit) endAfterK(k int) int {
	if k >= len(u.bases) {
		return u.end
	}
	return u.bases[k]
}

func (u unit) startForTrailingK(k int) int {
	n := len(u.bases)
	if k >= n {
		return u.start
	}
	return u.bases[n-k]
}

func ceilDiv4(n int) int { return (n + 3) / 4 }

func segment(s string) []unit {
	var units []unit
	i := 0
	for i < len(s) {
		start := i
		r, sz, valid := decodeAt(s, i)

		switch {
		case valid && unicode.IsSpace(r):
			i = attach(s, i+sz)
			units = append(units, unit{start: start, end: i, kind: kindSpace, cost: 0})

		case valid && isRegionalIndicator(r):
			i += sz
			if r2, sz2, ok := decodeAt(s, i); ok && isRegionalIndicator(r2) {
				i += sz2
			}
			i = attach(s, i)
			units = append(units, unit{start: start, end: i, kind: kindEmoji, cost: 2})

		case valid && isEmojiBase(r):
			i = parseEmoji(s, i)
			i = attach(s, i)
			units = append(units, unit{start: start, end: i, kind: kindEmoji, cost: 2})

		case valid && isASCIIAlnum(r):
			bases := make([]int, 0, 8)
			j := i
			for j < len(s) {
				r2, sz2, ok := decodeAt(s, j)
				if !ok {
					break
				}
				if isASCIIAlnum(r2) {
					bases = append(bases, j)
					j += sz2
					continue
				}
				if isAttachable(r2) {
					// Combining marks and stray ZWJ/FE0F glue to the run
					// without counting as base characters.
					j += sz2
					continue
				}
				break
			}
			units = append(units, unit{
				start: start,
				end:   j,
				kind:  kindAlnum,
				cost:  ceilDiv4(len(bases)),
				bases: bases,
			})
			i = j

		default:
			// An ordinary character, an isolated leading combining mark, a
			// stray format character with no preceding unit, or one invalid
			// UTF-8 byte.
			i = attach(s, i+sz)
			units = append(units, unit{start: start, end: i, kind: kindSingle, cost: 1})
		}
	}
	return units
}

func decodeAt(s string, i int) (r rune, size int, valid bool) {
	r, size = utf8.DecodeRuneInString(s[i:])
	if r == utf8.RuneError && size == 1 {
		return r, 1, false
	}
	return r, size, true
}

// attach consumes zero-cost characters that must stay with the preceding unit.
func attach(s string, i int) int {
	for i < len(s) {
		r, sz, ok := decodeAt(s, i)
		if !ok || !isAttachable(r) {
			break
		}
		i += sz
	}
	return i
}

func isAttachable(r rune) bool {
	return r == 0x200D || r == 0xFE0F || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}

func isASCIIAlnum(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

func isRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

func isSkinTone(r rune) bool { return r >= 0x1F3FB && r <= 0x1F3FF }

func isEmojiBase(r rune) bool {
	return (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF)
}

// parseEmoji consumes one emoji unit starting at a base character. The form is
//
//	base (modifier)? FE0F? (ZWJ base (modifier)? FE0F?)*
//
// where modifier is a skin tone. Everything after the base is optional and
// order-sensitive.
func parseEmoji(s string, i int) int {
	_, sz, _ := decodeAt(s, i)
	i += sz
	i = parseEmojiSegmentTail(s, i)
	for {
		if i >= len(s) {
			return i
		}
		r, zsz, ok := decodeAt(s, i)
		if !ok || r != 0x200D {
			return i
		}
		r2, sz2, ok2 := decodeAt(s, i+zsz)
		if !ok2 || !isEmojiBase(r2) {
			// A ZWJ that cannot be incorporated stays with this unit.
			return i
		}
		i += zsz + sz2
		i = parseEmojiSegmentTail(s, i)
	}
}

// parseEmojiSegmentTail consumes an optional skin-tone modifier followed by an
// optional FE0F.
func parseEmojiSegmentTail(s string, i int) int {
	if r, sz, ok := decodeAt(s, i); ok && isSkinTone(r) {
		i += sz
	}
	if r, sz, ok := decodeAt(s, i); ok && r == 0xFE0F {
		i += sz
	}
	return i
}
