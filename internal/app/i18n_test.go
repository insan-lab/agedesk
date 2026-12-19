package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rafidalhaque/agedesk/internal/crypt"
)

// TestErrorKindsTranslated checks that every error kind the backend can
// send has a message and a next step in the English strings, and that the
// Bengali skeleton has exactly the same keys.
func TestErrorKindsTranslated(t *testing.T) {
	load := func(name string) map[string]string {
		b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "i18n", name))
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	en, bn := load("en.json"), load("bn.json")
	kinds := map[string]bool{"duplicate": true}
	for _, k := range kindTable {
		kinds[k.kind] = true
	}
	for k := crypt.KindNone + 1; k <= crypt.KindUnsupportedVersion; k++ {
		kinds[k.String()] = true
	}
	for k := range kinds {
		for _, part := range []string{"message", "next"} {
			key := "errors." + k + "." + part
			if en[key] == "" {
				t.Errorf("en.json lacks %s", key)
			}
		}
	}
	for k := range en {
		if _, ok := bn[k]; !ok {
			t.Errorf("bn.json lacks %s", k)
		}
	}
	for k := range bn {
		if _, ok := en[k]; !ok {
			t.Errorf("bn.json has extra key %s", k)
		}
	}
}
