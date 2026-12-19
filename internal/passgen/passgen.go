// Package passgen generates word-based passphrases and estimates passphrase
// strength.
//
// The generator matches the age CLI: words drawn uniformly with crypto/rand
// from the 2048-word BIP39 English list (11 bits per word), joined with "-".
// The list is embedded from filippo.io/age v1.4.0 cmd/age/wordlist.go
// (BSD-3-Clause, Copyright 2019 The age Authors); it is the BIP-0039 English
// wordlist (SHA-256 2f5eed53…4dbda).
package passgen

import (
	"crypto/rand"
	_ "embed"
	"encoding/binary"
	"errors"
	"math"
	"strings"
)

//go:embed wordlist_bip39.txt
var wordlistText string

var (
	wordlist = strings.Fields(wordlistText)
	wordset  = func() map[string]bool {
		m := make(map[string]bool, len(wordlist))
		for _, w := range wordlist {
			m[w] = true
		}
		return m
	}()
)

// Recommended word counts (OQ-10).
const (
	WordsFile   = 10 // passphrase-encrypted files (CLI parity, ≈110 bits)
	WordsBackup = 10 // backup files
	WordsVault  = 8  // the vault (≈88 bits)

	MinWords = 1
	MaxWords = 64

	// Separator joins generated words (same as the age CLI).
	Separator = "-"
)

// BitsPerWord is log2(2048).
const BitsPerWord = 11.0

// ErrWordCount is returned for a word count outside MinWords..MaxWords.
var ErrWordCount = errors.New("word count out of range")

// Wordlist returns a copy of the embedded 2048-word list.
func Wordlist() []string { return append([]string(nil), wordlist...) }

// IsWord reports whether w (lowercase) is in the wordlist.
func IsWord(w string) bool { return wordset[w] }

func randomWord() (string, error) {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	// 65536 is a multiple of 2048, so the modulo is unbiased.
	return wordlist[int(binary.BigEndian.Uint16(b[:]))%len(wordlist)], nil
}

// GenerateBytes returns n random words joined by Separator as a byte slice,
// so the caller can secure.Zero it after use.
func GenerateBytes(n int) ([]byte, error) {
	if n < MinWords || n > MaxWords {
		return nil, ErrWordCount
	}
	out := make([]byte, 0, n*9)
	for i := 0; i < n; i++ {
		w, err := randomWord()
		if err != nil {
			clear(out)
			return nil, err
		}
		if i > 0 {
			out = append(out, Separator...)
		}
		out = append(out, w...)
	}
	return out, nil
}

// Generate returns n random words joined by Separator.
func Generate(n int) (string, error) {
	b, err := GenerateBytes(n)
	if err != nil {
		return "", err
	}
	s := string(b)
	clear(b)
	return s, nil
}

// GeneratedBits is the exact entropy of a generated n-word passphrase.
func GeneratedBits(n int) float64 { return float64(n) * BitsPerWord }

// Score thresholds in bits (see Estimate). Tuned for offline guessing
// against scrypt-protected files, stricter than zxcvbn's guess thresholds.
var scoreBits = [4]float64{25, 40, 55, 70}

// ScoreForBits maps an entropy estimate to a 0–4 score:
// 0 <25 bits, 1 <40, 2 <55, 3 <70, 4 ≥70.
func ScoreForBits(bits float64) int {
	for i, t := range scoreBits {
		if bits < t {
			return i
		}
	}
	return 4
}

// Strength is the result of Estimate.
type Strength struct {
	// Bits is the estimated entropy (log2 of guesses) of the passphrase.
	Bits float64
	// Score is 0 (very weak) … 4 (very strong).
	Score int
	// Feedback are stable message keys for the UI, e.g. "common-password".
	Feedback []string
}

func log2(x float64) float64 { return math.Log2(x) }

// Estimate returns a zxcvbn-style strength estimate. It finds the cheapest
// way to build the passphrase from known patterns — wordlist words (11 bits
// each), common passwords (by rank), leet substitutions, capitalisation,
// repeats, sequences, keyboard rows, years — and brute-force characters
// (log2 of the character pool each), letter runs (≈2.5 bits/letter), using
// dynamic programming over the
// string. It errs towards underestimating strength. It never stores or logs
// the passphrase.
func Estimate(pass string) Strength {
	runes := []rune(pass)
	n := len(runes)
	st := Strength{}
	if n == 0 {
		st.Feedback = []string{"empty"}
		return st
	}
	pool := charPool(runes)
	charBits := log2(float64(pool))
	lower := []rune(strings.ToLower(pass))
	if len(lower) != n { // case folding changed length; fall back
		lower = runes
	}
	norm := make([]rune, n)
	for i, r := range lower {
		norm[i] = unleet(r)
	}

	// best[i] = min bits to produce runes[:i]; kind[i] records the pattern.
	best := make([]float64, n+1)
	kind := make([]string, n+1)
	from := make([]int, n+1)
	for i := 1; i <= n; i++ {
		best[i] = math.Inf(1)
	}
	relax := func(i, j int, bits float64, k string) {
		if best[i]+bits < best[j] {
			best[j] = best[i] + bits
			kind[j] = k
			from[j] = i
		}
	}
	for i := 0; i < n; i++ {
		if math.IsInf(best[i], 1) {
			continue
		}
		relax(i, i+1, charBits, "brute")
		switch runes[i] {
		case '-': // the generator's own separator: free for an attacker
			relax(i, i+1, 0, "separator")
		case ' ', '_', '.', ',', '+', '/':
			relax(i, i+1, 1, "separator")
		}
		for j := i + 3; j <= n && j-i <= 20; j++ {
			cb := caseBits(runes[i:j])
			for v, sub := range []string{string(lower[i:j]), string(norm[i:j])} {
				extra := cb
				if v == 1 {
					extra += leetBits(lower[i:j], norm[i:j])
				}
				if rank, ok := commonRank[sub]; ok {
					relax(i, j, log2(float64(rank+1))+1+extra, "common-password")
				}
				if wordset[sub] {
					relax(i, j, BitsPerWord+extra, "word")
				}
			}
			if isRepeat(lower[i:j]) {
				relax(i, j, charBits+log2(float64(j-i)), "repeat")
			}
			if isSequence(lower[i:j]) {
				relax(i, j, log2(26)+log2(float64(j-i))+1, "sequence")
			}
			if j-i >= 4 && isKeyboard(string(lower[i:j])) {
				relax(i, j, 6+log2(float64(j-i)), "keyboard")
			}
			if j-i >= 4 && isLetters(norm[i:j]) {
				// Word-like letter runs not in the (small) embedded lists:
				// assume an attacker's dictionary/Markov model, ~2.5 bits per
				// letter plus a constant. Deliberately pessimistic.
				relax(i, j, 8+2.5*float64(j-i)+cb+leetBits(lower[i:j], norm[i:j]), "letters")
			}
			if j-i == 4 && isYear(lower[i:j]) {
				relax(i, j, log2(200), "year")
			}
		}
	}
	st.Bits = best[n]
	st.Score = ScoreForBits(st.Bits)

	seen := map[string]bool{}
	for j := n; j > 0; j = from[j] {
		seen[kind[j]] = true
	}
	if n < 12 {
		st.Feedback = append(st.Feedback, "too-short")
	}
	for _, k := range []string{"common-password", "repeat", "sequence", "keyboard", "year"} {
		if seen[k] {
			st.Feedback = append(st.Feedback, k)
		}
	}
	if st.Score < 3 {
		st.Feedback = append(st.Feedback, "use-generator")
	}
	return st
}

func charPool(rs []rune) int {
	var lower, upper, digit, symbol, other bool
	for _, r := range rs {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		case r < 128:
			symbol = true
		default:
			other = true
		}
	}
	p := 0
	if lower {
		p += 26
	}
	if upper {
		p += 26
	}
	if digit {
		p += 10
	}
	if symbol {
		p += 33
	}
	if other {
		p += 100
	}
	if p < 10 {
		p = 10
	}
	return p
}

// caseBits: all-lower 0, first-upper or all-upper 1, otherwise 1 bit per
// uppercase letter (bounded by length).
func caseBits(rs []rune) float64 {
	up, letters := 0, 0
	for _, r := range rs {
		if r >= 'A' && r <= 'Z' {
			up++
		}
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			letters++
		}
	}
	switch {
	case up == 0:
		return 0
	case up == letters || (up == 1 && rs[0] >= 'A' && rs[0] <= 'Z'):
		return 1
	}
	return float64(up)
}

var leet = map[rune]rune{'0': 'o', '1': 'i', '3': 'e', '4': 'a', '5': 's', '7': 't', '@': 'a', '$': 's', '!': 'i', '+': 't'}

func unleet(r rune) rune {
	if m, ok := leet[r]; ok {
		return m
	}
	return r
}

func leetBits(orig, norm []rune) float64 {
	n := 0
	for i := range orig {
		if orig[i] != norm[i] {
			n++
		}
	}
	return float64(n)
}

func isRepeat(rs []rune) bool {
	for _, r := range rs[1:] {
		if r != rs[0] {
			return false
		}
	}
	return true
}

func isSequence(rs []rune) bool {
	d := rs[1] - rs[0]
	if d != 1 && d != -1 {
		return false
	}
	for i := 2; i < len(rs); i++ {
		if rs[i]-rs[i-1] != d {
			return false
		}
	}
	return true
}

var keyboardRows = []string{"qwertyuiop", "asdfghjkl", "zxcvbnm", "1234567890", "qwertzuiop", "azertyuiop", "!@#$%^&*()"}

func isKeyboard(s string) bool {
	for _, row := range keyboardRows {
		if strings.Contains(row, s) || strings.Contains(reverse(row), s) {
			return true
		}
	}
	return false
}

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func isLetters(rs []rune) bool {
	for _, r := range rs {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

func isYear(rs []rune) bool {
	for _, r := range rs {
		if r < '0' || r > '9' {
			return false
		}
	}
	y := (int(rs[0]-'0')*1000 + int(rs[1]-'0')*100 + int(rs[2]-'0')*10 + int(rs[3]-'0'))
	return y >= 1900 && y < 2100
}
