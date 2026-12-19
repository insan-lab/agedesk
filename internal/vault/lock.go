package vault

import (
	"time"

	"github.com/rafidalhaque/agedesk/internal/secure"
)

// wipeLocked zeroes and drops all secrets and decrypted state.
func (v *Vault) wipeLocked() {
	for _, e := range v.entries {
		e.key.Wipe()
	}
	v.entries = nil
	secure.Zero(v.pass)
	v.pass = nil
	for i := range v.history {
		v.history[i] = HistoryEntry{}
	}
	v.history = nil
	v.historyDirty = false
	v.savedSSH = nil
	v.unlocked = false
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
	v.deadline = time.Time{}
}

// Lock flushes pending history, zeroes every secret held in memory and runs
// the OnLock callbacks. It is safe to call when already locked. The returned
// error only reports a failed history flush; the vault is locked anyway.
func (v *Vault) Lock() error { return v.lock(nil) }

// lock locks; if timer is non-nil it only locks if that timer is still the
// current auto-lock timer (so a concurrent Touch wins).
func (v *Vault) lock(timer *time.Timer) error {
	v.mu.Lock()
	if !v.unlocked || (timer != nil && v.timer != timer) {
		v.mu.Unlock()
		return nil
	}
	var err error
	if v.historyDirty {
		err = v.saveLocked(false)
	}
	v.wipeLocked()
	cbs := append([]func(){}, v.onLock...)
	v.mu.Unlock()
	for _, f := range cbs {
		f()
	}
	return err
}

// OnLock registers f to run after every lock (manual or automatic), e.g. to
// update the sidebar and cancel pending plugin prompts.
func (v *Vault) OnLock(f func()) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.onLock = append(v.onLock, f)
}

// SetAutoLock sets the idle timeout (0 disables auto-lock) and restarts the
// countdown.
func (v *Vault) SetAutoLock(d time.Duration) {
	v.mu.Lock()
	v.autoLock = d
	v.mu.Unlock()
	v.Touch()
}

// AutoLock returns the idle timeout.
func (v *Vault) AutoLock() time.Duration {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.autoLock
}

// Touch records user activity and restarts the auto-lock countdown.
func (v *Vault) Touch() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return
	}
	if v.timer != nil {
		v.timer.Stop()
		v.timer = nil
	}
	if v.autoLock <= 0 {
		v.deadline = time.Time{}
		return
	}
	v.deadline = v.now().Add(v.autoLock)
	var t *time.Timer
	t = time.AfterFunc(v.autoLock, func() {
		v.mu.Lock()
		cur := t
		v.mu.Unlock()
		v.lock(cur)
	})
	v.timer = t
}

// LockIfExpired locks the vault when the auto-lock deadline has passed on the
// wall clock. Go timers run on the monotonic clock, which stands still while
// the machine sleeps, so after a suspend the timer alone would leave the vault
// unlocked for the rest of the idle time (F-04). Callers poll this every few seconds.
func (v *Vault) LockIfExpired() bool {
	v.mu.Lock()
	expired := v.unlocked && !v.deadline.IsZero() && v.now().UnixNano() > v.deadline.UnixNano() // UnixNano: wall clock only
	v.mu.Unlock()
	if expired {
		v.lock(nil)
	}
	return expired
}

// LockDeadline returns when the vault will auto-lock (zero if locked or
// auto-lock is off), for the sidebar countdown.
func (v *Vault) LockDeadline() time.Time {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.deadline
}

// History returns the recent-activity list, newest last.
func (v *Vault) History() ([]HistoryEntry, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return nil, ErrLocked
	}
	return append([]HistoryEntry(nil), v.history...), nil
}

// HistoryEnabled reports whether recent activity is recorded.
func (v *Vault) HistoryEnabled() (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return false, ErrLocked
	}
	return v.historyEnabled, nil
}

// AddHistory records an activity (no-op when disabled). To avoid an scrypt
// run per operation, it is written to disk on Lock or FlushHistory.
func (v *Vault) AddHistory(h HistoryEntry) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	if !v.historyEnabled {
		return nil
	}
	if h.Time.IsZero() {
		h.Time = v.now().UTC().Truncate(time.Second)
	}
	v.history = append(v.history, h)
	if len(v.history) > MaxHistory {
		v.history = append([]HistoryEntry(nil), v.history[len(v.history)-MaxHistory:]...)
	}
	v.historyDirty = true
	return nil
}

// FlushHistory writes pending history now.
func (v *Vault) FlushHistory() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	if !v.historyDirty {
		return nil
	}
	return v.saveLocked(false)
}

// ClearHistory deletes all history (also from the .bak) and saves.
func (v *Vault) ClearHistory() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	old := v.history
	v.history = nil
	if err := v.saveLocked(true); err != nil {
		v.history = old
		return err
	}
	return nil
}

// SetHistoryEnabled turns recent activity on or off. Turning it off also
// clears it.
func (v *Vault) SetHistoryEnabled(on bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	prevOn, prevHist := v.historyEnabled, v.history
	v.historyEnabled = on
	purge := false
	if !on {
		v.history, purge = nil, true
	}
	if err := v.saveLocked(purge); err != nil {
		v.historyEnabled, v.history = prevOn, prevHist
		return err
	}
	return nil
}
