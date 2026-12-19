package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"sync"
	"time"
)

// clipboard copies text and, for secrets, clears it again after a delay
// (brief: 30–60 s) — but only if the clipboard still holds our value, so
// something the user copied afterwards is never wiped. Only an HMAC-SHA-256 of
// the secret under a random per-copy key is kept for that comparison, never
// the secret itself (an unsalted hash of a weak passphrase could be brute-forced
// from a memory dump, F-13).
type clipboard struct {
	rt    func() Runtime
	delay func() time.Duration
	after func(time.Duration, func()) stopper

	mu    sync.Mutex
	hash  *clipMAC
	timer stopper
	gen   uint64
}

type clipMAC struct{ key, mac [32]byte }

func newClipMAC(text string) *clipMAC {
	m := &clipMAC{}
	rand.Read(m.key[:])
	m.mac = m.of(text)
	return m
}

func (m *clipMAC) of(text string) (out [32]byte) {
	h := hmac.New(sha256.New, m.key[:])
	h.Write([]byte(text))
	copy(out[:], h.Sum(nil))
	return
}

type stopper interface{ Stop() bool }

func newClipboard(rt func() Runtime, delay func() time.Duration) *clipboard {
	return &clipboard{rt: rt, delay: delay, after: func(d time.Duration, f func()) stopper {
		return time.AfterFunc(d, f)
	}}
}

// copyPublic copies non-secret text (public keys, ciphertext: OQ-31) with
// no auto-clear. It cancels a pending clear of an earlier secret only in
// the sense that the clipboard no longer matches it.
func (c *clipboard) copyPublic(text string) error {
	return c.rt().ClipboardSet(text)
}

// copySecret copies text and schedules the clear. It returns the delay.
func (c *clipboard) copySecret(text string) (time.Duration, error) {
	if err := c.rt().ClipboardSet(text); err != nil {
		return 0, err
	}
	h := newClipMAC(text)
	d := c.delay()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
	}
	c.gen++
	gen := c.gen
	c.hash = h
	c.timer = c.after(d, func() { c.clearIf(gen) })
	return d, nil
}

// clearIf clears the clipboard if generation gen is still current and the
// clipboard still holds the secret.
func (c *clipboard) clearIf(gen uint64) {
	c.mu.Lock()
	if gen != c.gen || c.hash == nil {
		c.mu.Unlock()
		return
	}
	h := c.hash
	c.hash, c.timer = nil, nil
	c.mu.Unlock()
	c.clearMatching(h)
}

func (c *clipboard) clearMatching(h *clipMAC) {
	rt := c.rt()
	cur, err := rt.ClipboardGet()
	if err != nil {
		return
	}
	ch := h.of(cur)
	if subtle.ConstantTimeCompare(ch[:], h.mac[:]) == 1 {
		if rt.ClipboardSet("") == nil {
			rt.Emit(EventClipboardClear)
		}
	}
}

// clearNow clears a pending secret immediately (vault lock, app exit).
func (c *clipboard) clearNow() {
	c.mu.Lock()
	h := c.hash
	if c.timer != nil {
		c.timer.Stop()
	}
	c.hash, c.timer = nil, nil
	c.gen++
	c.mu.Unlock()
	if h != nil {
		c.clearMatching(h)
	}
}

// ClipboardService copies text from the UI. Secrets copied by Go itself
// (e.g. decrypted text in M4) use the same manager.
type ClipboardService struct{ a *App }

// CopyResult tells the UI whether (and when) the clipboard will be cleared.
type CopyResult struct {
	ClearsInSeconds int `json:"clearsInSeconds"` // 0 = not cleared
}

// CopyPublic copies a public key or other non-secret text (no auto-clear,
// OQ-31).
func (s *ClipboardService) CopyPublic(text string) (CopyResult, error) {
	return CopyResult{}, wrap(s.a.clip.copyPublic(text))
}

// CopySecret copies a secret the user typed or generated (e.g. a
// generated passphrase) and clears it after the configured delay.
func (s *ClipboardService) CopySecret(text string) (CopyResult, error) {
	d, err := s.a.clip.copySecret(text)
	return CopyResult{ClearsInSeconds: int(d / time.Second)}, wrap(err)
}
