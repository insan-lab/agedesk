# Sub-agent task: M1b — reconcile sitemap with the new mockups (NO app code)

Work in /home/cm/Documents/lab/agedesk. The owner added 24 new mockups to `design/`
(Adv*, Dlg*, Welcome, VaultPass, SetupDone, SharePub, PaperBackup, Unlock, Settings,
EmptyHome, EncryptText, DecryptText, Errors, Explorer, plus updated Sidebar, canvas.json).
Read them (strip <script>/<style>/tags to get text; check canvas.json for titles/notes).

1. Update `docs/SITEMAP.md`: map every `.dc.html` artboard to a screen/dialog, its mode
   (Simple/Advanced), entry points, and the FEATURE-MATRIX rows it covers. List any matrix
   features that have no mockup, and any mockup that conflicts with facts in
   `docs/FEATURE-MATRIX.md` (wrong sizes, wrong wording, impossible behaviour).
2. Append mockup copy/behaviour conflicts to `docs/OPEN-QUESTIONS.md` (or a "Mockup errata"
   section) with a recommended fix. Do not edit files in design/.
3. Append any decisions to `docs/DECISIONS.md` as D-0xx (M1).
Print a ≤10-line summary at the end.
