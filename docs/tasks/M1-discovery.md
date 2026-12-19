# Sub-agent task: M1 Discovery (NO app code)

You are working in /home/cm/Documents/lab/agedesk. Read `docs/prompt.md` (the full product brief,
especially "Step 0: Discovery") and `docs/DECISIONS.md`. Do NOT write application code.

## Steps
1. Clone age into `/tmp/age-src` (NOT into the repo): `git clone https://github.com/FiloSottile/age /tmp/age-src`
   and check out the latest release tag (>= v1.4.0). Record the exact tag + commit.
2. Read: README.md, `doc/*.ronn` (age, age-keygen, age-inspect, any others), the full `cmd/`
   directory (age, age-keygen, age-inspect, every age-plugin-* — pq, batchpass, tag, tagpq, …),
   and release notes for v1.2.x, v1.3.0, v1.3.1, v1.4.0 (`gh release view <tag> -R FiloSottile/age`).
3. Read the public Go API from source: root package `age`, `armor`, `agessh`, `plugin`, and any
   other exported packages (e.g. tag, pq/mlkem, inspect-related). Note `go.mod` Go version
   requirement vs local Go 1.24.4.
4. Verify anything uncertain against the installed CLI (`/usr/local/bin/age`, `age-keygen`, and any
   `age-inspect` / `age-plugin-*` you can `go build` from /tmp/age-src into /tmp/age-bin).
   Use scratch dirs under /tmp. Things you could not verify: mark **UNVERIFIED**.

## Deliverables (write these files)
- `docs/FEATURE-MATRIX.md`: one row per CLI flag, key type, recipient type, identity type, plugin,
  and library capability. Columns: Feature | What it does | CLI syntax | Go API | GUI placement
  (Simple / Advanced / CLI-mode only / Omitted) | Notes. Group into sections. Include the
  PQ/classic mixing rule exact behaviour (and its error), armor detection, passphrase/scrypt
  work factor, seekable/random-access decryption if present, plugin protocol (how a Go host
  drives plugins and handles PIN/touch prompts via `plugin.ClientUI` or equivalent), SSH key
  types supported, encrypted identity files, `-i` with passphrase-protected identity,
  `age-keygen -y`, `-pq`, inspect output fields (incl. JSON if present). Every omitted feature
  needs a documented reason.
- `docs/SITEMAP.md`: UI sitemap mapping screens to features, reconciled with the mockups in
  `design/` (read the `.dc.html` files; strip tags to get text). Screens: Sidebar, Home,
  Encrypt, Decrypt, Inspect, My keys, Contacts & groups, First-run wizard (create key → vault
  passphrase → backup → share → done), Settings, plus Advanced-only views. Mark Simple vs Advanced.
- `docs/OPEN-QUESTIONS.md`: security-relevant or ambiguous decisions needing the owner's input
  (e.g. vault format details, tar vs zip, QR size limits for ~2000-char PQ recipients,
  how to do "which of my keys can open this" given anonymous recipients, Windows ACLs, SOPS path).
  For each: options + your recommendation.
- Append new entries to `docs/DECISIONS.md` (format D-0xx (M1) …) for decisions you made.

Keep it factual and cite file paths/line refs in /tmp/age-src where helpful.
When finished, print a 15-line summary of findings, especially anything new in v1.3/v1.4.
