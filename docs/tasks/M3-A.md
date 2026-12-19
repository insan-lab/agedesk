# Sub-agent M3-A: Wails app shell + Go↔UI API layer
Repo /home/cm/Documents/lab/agedesk. Read docs/prompt.md, docs/DECISIONS.md (binding, esp.
D-039/D-040), docs/SITEMAP.md, docs/OPEN-QUESTIONS.md (recommendations accepted, incl. errata E-xx:
implement corrected wording), and the backend in internal/ (go doc). Mockups: design/*.dc.html
(serve with `python3 -m http.server` in design/ and screenshot with
`firefox --headless --screenshot out.png --window-size=1280,820 URL` to SEE them; read the HTML/CSS
for exact colours, spacing, fonts, radii). Sidebar.dc.html is the shared component.

## Do
0. Small backend items first: OQ-43 `unsupported-version` kind in internal/crypt (+test);
   D-039 decrypted-output perms default (0600 on unix, setting to change); verify OQ-35 (SOPS
   with SSH recipients, `sops` is installed) and record the result in DECISIONS/OPEN-QUESTIONS.
1. Install the wails CLI; scaffold the Wails v2 + Svelte + TS app at the repo root (`main.go`,
   `app.go` or `internal/app/`, `frontend/`, `wails.json`, `build/`). `wails build -tags webkit2_41`
   must work on Linux. Module path stays github.com/rafidalhaque/agedesk.
2. Go API layer (`internal/app`), bound to Wails: a thin service per area (Vault, Keys,
   Recipients/Contacts, Settings, Plugins; stub Encrypt/Decrypt/Inspect for M4). Rules:
   - Secrets never go to JS: no private key/plaintext-secret return values. Passphrases come IN from
     JS as strings (unavoidable), so convert them to []byte and zero them promptly. Secret copy-to-clipboard is
     done in Go (Wails clipboard runtime) with auto-clear after 45 s (only if the clipboard still
     holds our value). Paper backup/secret QR render in Go to an image data URL shown once, never stored in JS state.
   - DTOs carry only public data; errors become {kind, message key, next-step key} for i18n.
   - Auto-lock: vault timer + UI activity ping; emit Wails events (vault:locked, countdown).
   - Plugin ClientUI bridge → Wails events + response method (UI comes in M4, wire the plumbing now).
   - Call plugins.SanitizeEnv() at startup. Single-instance lock. File paths from OS args kept for M5.
   - Unit tests for internal/app (no Wails runtime needed: abstract runtime behind an interface).
3. Frontend shell: strict CSP meta + Wails asset-server headers (default-src 'self'; no eval,
   no remote; inline styles only if unavoidable, document it). Design tokens from the mockups
   (CSS variables), light + dark themes (follow OS, override in settings), shared Sidebar
   (Home, Lock/Encrypt, Unlock/Decrypt, Check/Inspect, My keys, Contacts, Settings; vault status +
   lock countdown + Lock now; Simple/Advanced toggle; "age v1.4.0 · offline"), hash router,
   i18n (`frontend/src/i18n/en.json` + `bn.json` skeleton with the same keys, tiny t() helper,
   no hardcoded UI strings), a11y basics (landmarks, focus rings, skip link, aria-live region for
   toasts, dialogs with focus trap + Esc). Reusable components: Button, Dialog, Toast, Badge
   (PQ/X25519/SSH/Plugin/Hardware), KeyText (truncated key + "N more characters"), PassphraseInput
   with strength meter + generator (calls Go passgen), EmptyState.
   Vault Unlock screen (design/Unlock.dc.html) + Home (Main.dc.html, EmptyHome.dc.html) wired to real data.
   Placeholder pages for the rest.
4. `go test ./...`, `make vet`, `npm run check` (svelte-check) and `npm run build` must pass. Add
   make targets `dev`, `build-linux`, `frontend-check`. Screenshot Home/Unlock in light + dark into
   /tmp/agedesk-shots and compare with the mockups; fix obvious mismatches.
Commit in sensible chunks (`git add` specific paths). Append decisions as D-0xx (M3).
Finish with a ≤15-line summary incl. API surface list for M3-B.
