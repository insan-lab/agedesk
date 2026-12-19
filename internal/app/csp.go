package app

import "net/http"

// ContentSecurityPolicy is the webview's CSP (also set as a <meta> tag by
// the frontend build). Everything comes from the embedded assets; images
// may be data: URLs (QR codes rendered in Go); no inline scripts, no eval,
// no inline style attributes, no remote content. Dynamic style values are
// set through the CSSOM (Svelte style: directives), which CSP doesn't
// restrict (D-042).
const ContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; font-src 'self'; connect-src 'self'; media-src 'none'; " +
	"object-src 'none'; frame-src 'none'; worker-src 'none'; base-uri 'none'; " +
	"form-action 'none'; frame-ancestors 'none'"

// SecurityHeaders is the Wails asset-server middleware adding the CSP and
// related headers to every response.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", cspForBuild())
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), usb=(), serial=(), hid=(), bluetooth=(), payment=()")
		next.ServeHTTP(w, r)
	})
}
