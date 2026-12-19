package passgen

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestWordlist(t *testing.T) {
	wl := Wordlist()
	if len(wl) != 2048 {
		t.Fatalf("len %d", len(wl))
	}
	// Canonical BIP-0039 English list hash.
	h := sha256.Sum256([]byte(strings.Join(wl, "\n") + "\n"))
	if hex.EncodeToString(h[:]) != "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda" {
		t.Fatal("wordlist hash mismatch")
	}
	wl[0] = "mutated"
	if Wordlist()[0] != "abandon" {
		t.Fatal("Wordlist must return a copy")
	}
	if !IsWord("zoo") || IsWord("lantern") {
		t.Fatal("IsWord")
	}
}

func TestGenerate(t *testing.T) {
	for _, n := range []int{1, WordsVault, WordsFile} {
		p, err := Generate(n)
		if err != nil {
			t.Fatal(err)
		}
		ws := strings.Split(p, Separator)
		if len(ws) != n {
			t.Fatalf("%d words: %q", n, p)
		}
		for _, w := range ws {
			if !IsWord(w) {
				t.Fatalf("not a word: %q", w)
			}
		}
	}
	for _, n := range []int{0, -1, MaxWords + 1} {
		if _, err := Generate(n); !errors.Is(err, ErrWordCount) {
			t.Fatalf("n=%d: %v", n, err)
		}
	}
	b, err := GenerateBytes(3)
	if err != nil || strings.Count(string(b), Separator) != 2 {
		t.Fatal(err, string(b))
	}
	if _, err := GenerateBytes(0); err == nil {
		t.Fatal("expected error")
	}
	// Rough uniformity: all words of many passphrases should be diverse.
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		p, _ := Generate(10)
		for _, w := range strings.Split(p, "-") {
			seen[w] = true
		}
	}
	if len(seen) < 1000 {
		t.Fatalf("only %d distinct words in 2000 draws", len(seen))
	}
	if GeneratedBits(10) != 110 {
		t.Fatal("GeneratedBits")
	}
}

func TestEstimate(t *testing.T) {
	gen, _ := Generate(WordsVault)
	cases := []struct {
		pass     string
		min, max int
	}{
		{"", 0, 0},
		{"password", 0, 0},
		{"P@ssw0rd", 0, 0},
		{"123456", 0, 0},
		{"aaaaaaaaaaaaaaaa", 0, 0},
		{"abcdefghijklmnop", 0, 1},
		{"qwertyuiop", 0, 0},
		{"Summer2024", 0, 1},
		{"Tr0ub4dor&3", 1, 2},
		{"correct-horse-battery-staple", 2, 4},
		{"abandon-ability-able-about-above-absent", 2, 3}, // 6 words = 66 bits
		{gen, 4, 4},
		{"kX9#mQ2$vL7!pR4&wZ8@", 4, 4},
	}
	for _, c := range cases {
		s := Estimate(c.pass)
		if s.Score < c.min || s.Score > c.max {
			t.Errorf("%q: score %d (%.1f bits), want %d..%d", c.pass, s.Score, s.Bits, c.min, c.max)
		}
	}
	// Generated passphrases are scored at (at most) their true entropy.
	if s := Estimate(gen); s.Bits > GeneratedBits(WordsVault)+0.01 {
		t.Errorf("generated estimate %.1f > %.1f", s.Bits, GeneratedBits(WordsVault))
	}
	fb := Estimate("password").Feedback
	if !slices.Contains(fb, "common-password") || !slices.Contains(fb, "too-short") || !slices.Contains(fb, "use-generator") {
		t.Fatalf("feedback %v", fb)
	}
	if !slices.Contains(Estimate("aaaaaaa").Feedback, "repeat") ||
		!slices.Contains(Estimate("abcdefg").Feedback, "sequence") ||
		!slices.Contains(Estimate("ghjkl!!x").Feedback, "keyboard") ||
		!slices.Contains(Estimate("x1987y").Feedback, "year") {
		t.Fatal("pattern feedback")
	}
	if Estimate("").Feedback[0] != "empty" {
		t.Fatal("empty feedback")
	}
	// Non-ASCII input works.
	if s := Estimate("পাসওয়ার্ড-বাংলা-১২৩"); s.Bits <= 0 {
		t.Fatal("unicode")
	}
	if Estimate("Password").Bits <= Estimate("password").Bits {
		t.Fatal("capitalisation should add a little")
	}
}

func TestScoreForBits(t *testing.T) {
	want := map[float64]int{0: 0, 24.9: 0, 25: 1, 39: 1, 40: 2, 54: 2, 55: 3, 69: 3, 70: 4, 110: 4}
	for b, s := range want {
		if ScoreForBits(b) != s {
			t.Errorf("ScoreForBits(%v) = %d, want %d", b, ScoreForBits(b), s)
		}
	}
}
