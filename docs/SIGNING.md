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
4. **SignPath.io Foundation** (free, for qualifying open-source projects): a real CA-issued cert at no cost, but signing runs through SignPath's own CI integration
   (a GitHub Action that uploads the unsigned artifact and downloads it back signed), not `osslsigncode`/`SIGN_HOOK` as-is — apply at <https://signpath.io/pricing> (Foundation tier),
   wait for their review, then adapt the "Build, package, sign" step in `release.yml` to call their action instead of `SIGN_HOOK`.

A self-signed certificate (`New-SelfSignedCertificate`) is **not** in this list: it has no reputation with Microsoft, so it does nothing for a public download —
it only helps if you also push the certificate's public half onto every machine's Trusted Root + Trusted Publishers store yourself (GPO/Intune/`certutil`), which only
fits a fleet you control, not GitHub Releases users.

## Without a cert: winget and Scoop
Both skip SmartScreen entirely for users who install through them, signed or not — they download and run the installer themselves, so Windows never applies the
Mark-of-the-Web that triggers the check. It does nothing for someone who downloads the `.exe` from the GitHub Releases page in a browser; those users still see the warning.
- **Scoop** (works today, self-hosted bucket, no approval needed): `bucket/agedesk.json` in this repo. Users run `scoop bucket add agedesk https://github.com/insan-lab/agedesk`
  then `scoop install agedesk/agedesk`. Bump `version`, `url` and `hash` (the zip's `SHA256SUMS` entry) on each release.
- **winget**: manifests are in `packaging/winget/` (identifier `InsanLab.AgeDesk`), pointed at the real v0.1.0 release asset and its SHA-256. Getting them live needs a PR to
  the public [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) repo under `manifests/i/InsanLab/AgeDesk/0.1.0/`; their automated validation also runs a
  SmartScreen check on the download URL itself (GitHub Releases usually has enough domain reputation to pass even unsigned, but it isn't guaranteed). Bump the version,
  URL and `InstallerSha256` the same way on each release, and copy the three files into a new `manifests/i/InsanLab/AgeDesk/<version>/` folder for the PR.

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
