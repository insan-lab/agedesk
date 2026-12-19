package app

// CryptoService is the M4 placeholder for Encrypt / Decrypt / Inspect. The
// methods exist so the frontend bindings and routes are stable; they
// return a "not-implemented" error until M4.
type CryptoService struct{ a *App }

// Encrypt (M4).
func (s *CryptoService) Encrypt() error { return wrap(errNotImplemented) }

// Decrypt (M4).
func (s *CryptoService) Decrypt() error { return wrap(errNotImplemented) }

// Inspect (M4).
func (s *CryptoService) Inspect() error { return wrap(errNotImplemented) }
