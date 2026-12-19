package app

import (
	"github.com/rafidalhaque/agedesk/internal/passgen"
)

// PassService generates passphrases and estimates their strength (for the
// PassphraseInput component). A generated passphrase must be shown to the
// user so they can write it down, so it is returned to the UI — the one
// deliberate exception to "no secrets to JS" (D-042).
type PassService struct{ a *App }

// Policy tells the UI the word counts (OQ-10) and the minimum score.
type Policy struct {
	VaultWords  int `json:"vaultWords"`
	BackupWords int `json:"backupWords"`
	FileWords   int `json:"fileWords"`
	MinScore    int `json:"minScore"`
}

// Policy returns the passphrase policy.
func (s *PassService) Policy() Policy {
	return Policy{VaultWords: passgen.WordsVault, BackupWords: passgen.WordsBackup,
		FileWords: passgen.WordsFile, MinScore: MinScore}
}

// Generate returns words random BIP39 words joined by "-" (age CLI style).
func (s *PassService) Generate(words int) (string, error) {
	p, err := passgen.Generate(words)
	return p, wrap(err)
}

// StrengthDTO is the strength meter state.
type StrengthDTO struct {
	Bits     float64  `json:"bits"`
	Score    int      `json:"score"` // 0–4
	Feedback []string `json:"feedback"`
	// OK means the score meets the policy for vault/backup passphrases.
	OK bool `json:"ok"`
}

// Estimate scores a passphrase. Nothing is stored or logged.
func (s *PassService) Estimate(pass string) StrengthDTO {
	st := passgen.Estimate(pass)
	return StrengthDTO{Bits: st.Bits, Score: st.Score, Feedback: nonNil(st.Feedback), OK: pass != "" && st.Score >= MinScore}
}
