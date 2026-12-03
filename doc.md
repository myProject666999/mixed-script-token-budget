# Token counting and budgeted truncation

`tokenbudget` counts tokens in mixed Chinese/English/emoji text and truncates
text to a token budget without ever splitting an indivisible unit. It depends
only on the Go standard library (Go 1.27).

```go
type Result struct {
	Text   string // a contiguous byte slice of the input
	Tokens int    // Count(Text)
	Cut    bool   // whether the input had to be shortened
}

func Count(text string) int
func Head(text string, budget int) (Result, error) // keep the beginning
func Tail(text string, budget int) (Result, error) // keep the end
```

A negative budget returns `ErrNegativeBudget`. Text that already fits is
returned verbatim, whitespace and all, with `Cut == false`.

## The rules in brief

The text is first split into indivisible units. Each unit carries a token cost:

- **Emoji units cost 2 each**, however many code points they contain: a pair of
  regional indicators (`1F1E6`–`1F1FF`, a lone one counting on its own), or an
  emoji base (`1F300`–`1FAFF` or `2600`–`27BF`) optionally followed by one skin
  tone (`1F3FB`–`1F3FF`) and one `FE0F`, joined by `200D` to further emoji
  segments.
- **Alphanumeric runs** — the longest run of ASCII letters/digits — cost
  `ceil(n/4)`, where `n` counts base characters only. Attached combining marks
  are not counted.
- **Whitespace** (newlines, tabs, ideographic space) costs 0.
- **Combining marks** (Mn/Me) and stray `200D`/`FE0F` attach to the preceding
  unit for free; a combining mark at the very start of the text stands alone and
  costs 1.
- **Everything else** — Han, kana, hangul, fullwidth letters/digits, all
  punctuation and symbols, non-ASCII letters — costs 1 per character.
- **Invalid UTF-8 bytes** each cost 1 and are preserved byte-for-byte, never
  replaced with U+FFFD.

## Why a four-characters-per-token run may be cut mid-string

An alphanumeric run is costed by its length, not by its content: a run of
`n` base characters is `ceil(n/4)` tokens. Because the cost is determined purely
by how many characters are present, any prefix of the run is a valid, precisely
costed unit of its own. Cutting `abcdefghij` (3 tokens) at budget 2 yields
`abcdefgh` (2 tokens), and the *suffix* `cdefghij` is equally well formed at 2
tokens. Nothing semantic lives inside the run: there is no character that
carries meaning only relative to its neighbours, unlike an emoji ZWJ sequence or
a combining mark, which are therefore never split. The run is the one kind of
unit the budget is allowed to halve, and it does so on a base-character
boundary — never inside a combining sequence attached to a base character.

## Why Head and Tail recount differently

Both directions must return a run of text whose own `Count` equals the reported
`Tokens` and fits the budget. When a run is cut, Head keeps the leading `k`
characters and Tail keeps the trailing `k` characters, where `k` is chosen so
that `ceil(k/4)` fits the remaining budget. Because a run's cost depends on its
*own* length, the prefix and the suffix are both recounted from scratch, and
the cutting point is chosen independently in each direction.

Concretely, `abcdefghij` is 3 tokens. At budget 2:

- **Head** keeps the longest prefix that is ≤ 2 tokens — `abcdefgh`.
- **Tail** keeps the longest suffix that is ≤ 2 tokens — `cdefghij`.

Two characters are dropped, but not the same two: the prefix loses its tail,
the suffix loses its head, so the surviving content differs. This is not a bug
to be smoothed over; it is the direct consequence of recounting each candidate
fragment by its own length. The same effect shows up in example 5, where Head
and Tail at neighbouring budgets land on different characters of the shared
`Hello world` run.

## Trimming whitespace at the cut edge

A truncated result drops whitespace at the cut edge, but only whole whitespace
units, and any combining marks attached to them go with them. Since whitespace
costs 0, dropping it never changes `Tokens`. Text that fits is returned
untouched, so trimming happens only when `Cut` is true.

## Property

For any text and budget, `Head`/`Tail` return a fragment with
`Tokens == Count(Text) ≤ budget`; when `Cut` is true, merging the next
non-whitespace unit (a single character if that unit is inside an alphanumeric
run) always pushes the count over budget. Splitting the text at any genuine unit
boundary gives two counts that sum to the whole, as long as that boundary is not
inside an alphanumeric run.
