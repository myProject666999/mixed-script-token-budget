package tokenbudget

import (
	"errors"
	"math/rand"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// Convenience spellings for characters that are easy to mangle in source.
const (
	ac             = "́"          // combining acute accent (Mn)
	zwj            = "‍"          // zero width joiner
	vs16           = "️"          // emoji variation selector
	tone1          = "\U0001F3FB" // light skin tone
	tone4          = "\U0001F3FD" // medium skin tone
	thumbs         = "\U0001F44D" // thumbs up
	smile          = "\U0001F600" // grinning face
	heart          = "❤"          // heavy black heart
	family         = "\U0001F468" + zwj + "\U0001F469" + zwj + "\U0001F467"
	flagCNUS       = "\U0001F1E8\U0001F1F3\U0001F1FA\U0001F1F8"
	flagCNjoiner   = "\U0001F1E8\U0001F1F3\U0001F1FA"
	riA, riB, riC  = "\U0001F1E6", "\U0001F1E7", "\U0001F1E8"
	fullA, fullOne = "Ａ", "１" // fullwidth A and 1
)

func TestCountExamples(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"你好，world!", 6},
		{"GPT4o支持128k上下文", 8},
		{"abcd", 1},
		{"abcde", 2},
		{"ab cd", 2},
		{"好" + thumbs + tone4 + "好", 4},
		{flagCNUS, 4},
		{family, 2},
		{flagCNjoiner, 4},
		{"cafe" + ac + "s", 2},
		{"abcdefghij", 3},
		{"他说：“Hello world”，" + smile + "。", 13},
		{"你好 \n 世界 abc", 5},
		{"x" + smile + smile + smile, 7},
		{"日本語のテキスト、한국어", 12},
		{"a-b_c 12.5", 8},
		{fullA + fullOne, 2},
		{"   \t\n", 0},
		{riA + riB + riC, 4},
		{thumbs + zwj + "A", 3},
		{"a" + tone4, 3},
		{thumbs + tone4 + tone4, 4},
		{heart + vs16 + tone4, 4},
		{"e" + ac + "bcde", 2},
		{"好  " + ac + "你", 2},
		{"a" + strings.Repeat(ac, 1000), 1},
	}
	for _, c := range cases {
		if got := Count(c.text); got != c.want {
			t.Errorf("Count(%q) = %d, want %d", c.text, got, c.want)
		}
	}
}

func TestInvalidBytes(t *testing.T) {
	text := "a\xffb" // 0xFF is not valid UTF-8; each such byte is its own unit.
	if got := Count(text); got != 3 {
		t.Fatalf("Count(%q) = %d, want 3", text, got)
	}
	if r := getHead(t, text, 2); r.Text != "a\xff" || r.Tokens != 2 || !r.Cut {
		t.Fatalf("Head(%q, 2) = %+v", text, r)
	}
	if r := getTail(t, text, 2); r.Text != "\xffb" || r.Tokens != 2 || !r.Cut {
		t.Fatalf("Tail(%q, 2) = %+v", text, r)
	}
}

func TestHeadExamples(t *testing.T) {
	cases := []struct {
		text   string
		budget int
		want   string
	}{
		{"你好\n", 5, "你好\n"},
		{"你好\n", 1, "你"},
		{"cafe" + ac + "s", 1, "cafe" + ac},
		{"abcdefghij", 2, "abcdefgh"},
		{"他说：“Hello world”，" + smile + "。", 7, "他说：“Hello worl"},
		{"他说：“Hello world”，" + smile + "。", 9, "他说：“Hello world”"},
		{"他说：“Hello world”，" + smile + "。", 11, "他说：“Hello world”，"},
		{"他说：“Hello world”，" + smile + "。", 12, "他说：“Hello world”，" + smile},
		{"你好 \n 世界 abc", 2, "你好"},
		{"x" + smile + smile + smile, 5, "x" + smile + smile},
		{"x" + smile + smile + smile, 4, "x" + smile},
		{"好" + thumbs + tone4 + "好", 3, "好" + thumbs + tone4},
		{"好" + thumbs + tone4 + "好", 2, "好"},
		{thumbs + zwj + "A", 2, thumbs + zwj},
		{thumbs + zwj + "A", 1, ""},
		{"a" + tone4, 2, "a"},
		{thumbs + tone4 + tone4, 2, thumbs + tone4},
		{heart + vs16 + tone4, 3, heart + vs16},
		{heart + vs16 + tone4, 4, heart + vs16 + tone4},
		{"e" + ac + "bcde", 1, "e" + ac + "bcd"},
		{"好  " + ac + "你", 1, "好"},
		{"a" + strings.Repeat(ac, 1000), 1, "a" + strings.Repeat(ac, 1000)},
		{"a" + strings.Repeat(ac, 1000), 0, ""},
		{"你好", 0, ""},
		{riA + riB + riC, 2, riA + riB},
		{fullA + fullOne, 1, fullA},
	}
	for _, c := range cases {
		checkHeadCase(t, c.text, c.budget, c.want)
	}
}

func TestTailExamples(t *testing.T) {
	cases := []struct {
		text   string
		budget int
		want   string
	}{
		{"abcdefghij", 2, "cdefghij"},
		{"他说：“Hello world”，" + smile + "。", 5, "”，" + smile + "。"},
		{"他说：“Hello world”，" + smile + "。", 6, "orld”，" + smile + "。"},
		{"他说：“Hello world”，" + smile + "。", 7, "world”，" + smile + "。"},
		{"你好 \n 世界 abc", 2, "界 abc"},
		{thumbs + zwj + "A", 2, "A"},
		{"a" + tone4, 2, tone4},
		{thumbs + tone4 + tone4, 2, tone4},
		{"e" + ac + "bcde", 1, "bcde"},
		{riA + riB + riC, 2, riC},
		{riA + riB + riC, 3, riC},
		{riA + riB + riC, 4, riA + riB + riC},
		{"你好", 0, ""},
	}
	for _, c := range cases {
		r := getTail(t, c.text, c.budget)
		if r.Text != c.want {
			t.Errorf("Tail(%q, %d) = %q, want %q", c.text, c.budget, r.Text, c.want)
		}
		checkResultInvariants(t, c.text, c.budget, r, true)
	}
}

func checkHeadCase(t *testing.T, text string, budget int, want string) {
	t.Helper()
	r := getHead(t, text, budget)
	if r.Text != want {
		t.Errorf("Head(%q, %d) = %q, want %q", text, budget, r.Text, want)
	}
	if !strings.HasPrefix(text, r.Text) {
		t.Errorf("Head(%q, %d) result %q is not a prefix", text, budget, r.Text)
	}
	checkResultInvariants(t, text, budget, r, false)
}

func checkResultInvariants(t *testing.T, text string, budget int, r Result, tail bool) {
	t.Helper()
	if r.Tokens != Count(r.Text) {
		t.Errorf("Tokens = %d but Count(Text) = %d", r.Tokens, Count(r.Text))
	}
	if r.Tokens > budget {
		t.Errorf("Tokens = %d exceeds budget %d", r.Tokens, budget)
	}
	wantCut := r.Text != text
	if r.Cut != wantCut {
		t.Errorf("Cut = %v, want %v", r.Cut, wantCut)
	}
}

func TestUntouchedWhenItFits(t *testing.T) {
	for _, text := range []string{"", "   ", "\n\t", "你好\n", " 你好 ", " 　 "} {
		for _, budget := range []int{Count(text), Count(text) + 1, 100} {
			h := getHead(t, text, budget)
			if h.Text != text || h.Cut || h.Tokens != Count(text) {
				t.Errorf("Head(%q, %d) = %+v, want verbatim", text, budget, h)
			}
			ta := getTail(t, text, budget)
			if ta.Text != text || ta.Cut || ta.Tokens != Count(text) {
				t.Errorf("Tail(%q, %d) = %+v, want verbatim", text, budget, ta)
			}
		}
	}
}

func TestNegativeBudget(t *testing.T) {
	for _, f := range []func(string, int) (Result, error){Head, Tail} {
		if _, err := f("你好", -1); !errors.Is(err, ErrNegativeBudget) {
			t.Errorf("negative budget: got err %v, want ErrNegativeBudget", err)
		}
	}
}

func getHead(t *testing.T, text string, budget int) Result {
	t.Helper()
	r, err := Head(text, budget)
	if err != nil {
		t.Fatalf("Head(%q, %d) error: %v", text, budget, err)
	}
	return r
}

func getTail(t *testing.T, text string, budget int) Result {
	t.Helper()
	r, err := Tail(text, budget)
	if err != nil {
		t.Fatalf("Tail(%q, %d) error: %v", text, budget, err)
	}
	return r
}

func TestAdditivityAtUnitBoundaries(t *testing.T) {
	texts := []string{
		"你好，world!",
		"好" + thumbs + tone4 + "好",
		family,
		"a" + tone4 + "b",
		"e" + ac + "bcde",
		"你好 \n 世界 abc",
		riA + riB + riC,
		heart + vs16 + tone4,
		"abc" + ac + "def ghi",
	}
	for _, text := range texts {
		units := segment(text)
		for i := 1; i < len(units); i++ {
			left := text[:units[i].start]
			right := text[units[i].start:]
			if got, want := Count(left)+Count(right), Count(text); got != want {
				t.Errorf("additivity for %q at %d: %d != %d", text, units[i].start, got, want)
			}
		}
	}
}

// TestRandomProperties drives broad property checks over a random mix of
// Chinese, Japanese, Korean, emoji, combining marks, whitespace and invalid
// bytes.
func TestRandomProperties(t *testing.T) {
	src := rand.New(rand.NewSource(1))
	alphabet := []string{
		"a", "b", "Z", "0", "9", " ", "\n", "\t", "　",
		"你", "好", "世", "界", "日", "本", "語", "の", "テ", "キ",
		"한", "국", "어", "，", "。", "“", "”", "-", "_", ".",
		ac, ac, "̈", zwj, vs16, "⃣",
		smile, thumbs, tone1, tone4, heart, "☀",
		riA, riB, riC, "\U0001F468", "\U0001F469", "\U0001F467",
		"\xff", "\xc3\x28", "\x80",
	}
	for iter := 0; iter < 1500; iter++ {
		var b strings.Builder
		for n := src.Intn(40); n > 0; n-- {
			b.WriteString(alphabet[src.Intn(len(alphabet))])
		}
		text := b.String()
		total := Count(text)

		for budget := 0; budget <= total+3; budget++ {
			checkHeadProperties(t, text, budget)
			checkTailProperties(t, text, budget)
		}

		units := segment(text)
		for i := 1; i < len(units); i++ {
			left, right := text[:units[i].start], text[units[i].start:]
			if got, want := Count(left)+Count(right), total; got != want {
				t.Fatalf("additivity %q at %d: %d != %d", text, units[i].start, got, want)
			}
		}
	}
}

func checkHeadProperties(t *testing.T, text string, budget int) {
	t.Helper()
	r, err := Head(text, budget)
	if err != nil {
		t.Fatalf("Head(%q, %d): %v", text, budget, err)
	}
	if r.Tokens != Count(r.Text) {
		t.Fatalf("Head(%q, %d).Tokens != Count(Text)", text, budget)
	}
	if r.Tokens > budget {
		t.Fatalf("Head(%q, %d).Tokens = %d over budget", text, budget, r.Tokens)
	}
	if !strings.HasPrefix(text, r.Text) {
		t.Fatalf("Head(%q, %d) = %q not a prefix", text, budget, r.Text)
	}
	if !r.Cut {
		if r.Text != text || budget < Count(text) {
			t.Fatalf("Head(%q, %d) uncut but %q / budget too small", text, budget, r.Text)
		}
		return
	}
	if r.Text != text && lastIsSpace(r.Text) {
		t.Fatalf("Head(%q, %d) = %q ends in whitespace", text, budget, r.Text)
	}
	next := nextNonSpaceCost(text, len(r.Text))
	if next < 0 {
		t.Fatalf("Head(%q, %d) cut but nothing follows", text, budget)
	}
	if r.Tokens+next <= budget {
		t.Fatalf("Head(%q, %d) = %q tokens=%d; next cost %d still fits",
			text, budget, r.Text, r.Tokens, next)
	}
}

func checkTailProperties(t *testing.T, text string, budget int) {
	t.Helper()
	r, err := Tail(text, budget)
	if err != nil {
		t.Fatalf("Tail(%q, %d): %v", text, budget, err)
	}
	if r.Tokens != Count(r.Text) {
		t.Fatalf("Tail(%q, %d).Tokens != Count(Text)", text, budget)
	}
	if r.Tokens > budget {
		t.Fatalf("Tail(%q, %d).Tokens = %d over budget", text, budget, r.Tokens)
	}
	if !strings.HasSuffix(text, r.Text) {
		t.Fatalf("Tail(%q, %d) = %q not a suffix", text, budget, r.Text)
	}
	if !r.Cut {
		if r.Text != text || budget < Count(text) {
			t.Fatalf("Tail(%q, %d) uncut but %q / budget too small", text, budget, r.Text)
		}
		return
	}
	if r.Text != text && firstIsSpace(r.Text) {
		t.Fatalf("Tail(%q, %d) = %q starts with whitespace", text, budget, r.Text)
	}
	prev := prevNonSpaceCost(text, len(text)-len(r.Text))
	if prev < 0 {
		t.Fatalf("Tail(%q, %d) cut but nothing precedes", text, budget)
	}
	if r.Tokens+prev <= budget {
		t.Fatalf("Tail(%q, %d) = %q tokens=%d; next cost %d still fits",
			text, budget, r.Text, r.Tokens, prev)
	}
}

func firstIsSpace(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsSpace(r)
}

func lastIsSpace(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return unicode.IsSpace(r)
}

// nextNonSpaceCost returns the cost of the next non-whitespace unit at or
// after pos. Inside an alphanumeric string a single character costs 1.
func nextNonSpaceCost(text string, pos int) int {
	for _, u := range segment(text) {
		if u.end <= pos {
			continue
		}
		if u.start >= pos {
			if u.kind == kindSpace {
				continue
			}
			return u.cost
		}
		return 1 // pos falls inside this unit: an alphanumeric base char
	}
	return -1
}

// prevNonSpaceCost mirrors nextNonSpaceCost leftward.
func prevNonSpaceCost(text string, pos int) int {
	units := segment(text)
	for i := len(units) - 1; i >= 0; i-- {
		u := units[i]
		if u.start >= pos {
			continue
		}
		if u.end <= pos {
			if u.kind == kindSpace {
				continue
			}
			return u.cost
		}
		return 1
	}
	return -1
}
