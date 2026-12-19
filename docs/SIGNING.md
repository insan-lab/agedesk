# Code signing (Windows Authenticode)

Releases are **unsigned** until the owner supplies a certificate; the release workflow detects that and skips signing with a warning (and Windows SmartScreen will warn on the
installer). Nothing in the repo contains a certificate or key.

## Options
1. **OV/EV certificate (PFX)**: bought from a CA; EV gives immediate SmartScreen reputation, OV builds it over time. Works with the CI path below (osslsigncode on the Linux runner).
2. **Azure Trusted Signing** (cloud, short-lived certs, no PFX to guard): needs a Windows runner or the signing client; replace the `SIGN_HOOK` script with a call to its
   `signtool` dlib (`/dlib Azure.CodeSigning.Dlib.dll /dc metadata.json`). Add `azure/login` + secrets `AZURE_*`; same `SIGN_HOOK` contract.
3. **signtool + local token** (hardware EV key): sign on the owner's Windows PC after downloading the unsigned release assets:
   `signtool sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 /a agedesk.exe agedesk-cli.exe`, then rebuild the installer around the signed exes
   (`makensis` with the signed paths) and sign the installer too. Re-publish `SHA256SUMS` afterwards.

## CI wiring (`release.yml`, windows job)
- GitHub → Settings → Secrets and variables → Actions → **Repository secrets** (or an Environment with required reviewers, better):
  `WIN_SIGN_PFX_B64` = `base64 -w0 cert.pfx`, `WIN_SIGN_PASSWORD` = its password. Optional repository *variable* `WIN_SIGN_TIMESTAMP` (RFC 3161 URL; default DigiCert's).
- The secrets are given only to the "Prepare signing" and "Build, package, sign" steps, not to the whole job (F-08), so `npm ci` and other steps never see them. If both exist the "Prepare signing" step decodes the PFX to `$RUNNER_TEMP`, sets `SIGN_HOOK=build/windows/sign.sh`, and `build/windows/package-windows.sh` signs `agedesk.exe`
  and `agedesk-cli.exe` **before** they go into the zip and installer, then signs the installer. The PFX is deleted in an `always()` step. If a secret is missing the step is skipped
  and the job prints a warning. Secrets are never available to pull-request workflows from forks, and only `release.yml` (tag push) uses them.
- Always timestamp (`-ts`): the signature stays valid after the certificate expires.

## Verify
```powershell
Get-AuthenticodeSignature .\AgeDesk-0.1.0-windows-amd64-setup.exe | Format-List Status, StatusMessage, SignerCertificate, TimeStamperCertificate
signtool verify /pa /v .\agedesk.exe
```
`Status` must be `Valid`. On Linux: `osslsigncode verify -in file.exe`. Also check `SHA256SUMS` (it covers the signed files, because it is computed after signing).
Signed files differ from the reproducible unsigned build only by the signature block (see `docs/REPRODUCIBLE.md`).
