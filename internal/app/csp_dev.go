//go:build dev

package app

// `wails dev` serves the frontend through Vite, which injects <style> tags
// and talks to its HMR websocket; production builds use the strict policy.
func cspForBuild() string {
	return "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; font-src 'self'; connect-src 'self' ws: http://localhost:*; " +
		"object-src 'none'; base-uri 'none'; form-action 'none'"
}
