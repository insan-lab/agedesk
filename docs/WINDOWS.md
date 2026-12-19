# Windows: installer, integration, plugin consoles

Status: built from Linux by CI and by `make package-windows`; **not run on a Windows machine yet** (see `docs/MANUAL-TESTS.md`). Decisions: D-062 … D-064.

## What the installer does (`build/windows/installer/project.nsi`)
- **No admin.** `RequestExecutionLevel user`; installs to `%LOCALAPPDATA%\Programs\AgeDesk`; writes only under `HKCU`, so no UAC prompt and nothing machine-wide.
- Files: `agedesk.exe`, `agedesk-cli.exe` (D-059), `LICENSE.txt`, `uninstall.exe`. Start menu shortcut "AgeDesk" (no desktop shortcut).
- `.age` association: ProgID `AgeDesk.age` (`HKCU\Software\Classes`), registered under `.age\OpenWithProgids` so a default the user chose is not overridden; the
  `.age` default value is claimed only when empty. Double-click runs `agedesk.exe "%1"` (content-based routing picks Decrypt).
- Explorer context menu: **Encrypt with AgeDesk** on every file (`*`) and folder (`Directory`) → `agedesk.exe --encrypt "%1"`; **Decrypt with AgeDesk** on `.age`
  files (`SystemFileAssociations\.age`) → `--decrypt "%1"`. With several files selected Explorer starts one process per file; the single-instance lock forwards
  each to the running window (`app:open-paths`), so they end up queued together. On Windows 11 the entries are under "Show more options" (the new compact menu needs a
  packaged COM extension, out of scope for v0.1).
- Uninstaller removes exactly what the installer wrote (registry keys above, shortcut, install dir, the WebView2 cache `%AppData%\agedesk.exe`). It **keeps
  `%AppData%\AgeDesk`** (vault, settings, history) and, unless silent (`/S`), tells the user so and offers to open that folder.
- `agedesk-cli.exe` is not added to PATH. To use it from any shell: `[Environment]::SetEnvironmentVariable('Path', $env:Path + ';' + "$env:LOCALAPPDATA\Programs\AgeDesk", 'User')`.
- Silent install/uninstall for scripts: `AgeDesk-<ver>-windows-amd64-setup.exe /S` and `"%LOCALAPPDATA%\Programs\AgeDesk\uninstall.exe" /S`.

## WebView2
AgeDesk's window is a WebView2 control. It is part of Windows 11 and of current Windows 10. The installer does **not** bundle the evergreen bootstrapper (it
downloads at install time, has no stable hash to pin, and the app is offline-first). If the runtime is missing the installer says so and links the download page;
for an air-gapped machine, take the "Evergreen Standalone Installer" (offline, ~170 MB) from <https://developer.microsoft.com/microsoft-edge/webview2/> on another
computer and run it first. The portable zip has the same requirement.

## Plugin console windows (OQ-13)
`filippo.io/age/plugin` starts `age-plugin-*` with `exec.Command(...)` and exposes no hook to set `SysProcAttr` (no `CREATE_NO_WINDOW`), a context or a timeout
(`plugin/client.go`). `agedesk.exe` is a windows-subsystem (GUI) program with no console, and the plugins are console programs, so Windows gives each plugin process
**its own console window**. Expected effect (**unverified, needs Windows**): a black window flashes, or stays open while the plugin waits for a touch / PIN, once per
plugin call. It does not leak secrets (PIN prompts go through AgeDesk's own dialog via the ClientUI bridge), it is cosmetic. Cancel in the UI stops AgeDesk waiting;
the plugin process ends when the plugin gives up or its stdin closes.

Chosen: accept and document (D-063). Upstream issue text for the owner to file at <https://github.com/FiloSottile/age>:

> **plugin: allow callers to customise the plugin subprocess (SysProcAttr / context)**
> `plugin.Client` runs `age-plugin-*` via `exec.Command` with no way to configure it. A GUI application on Windows (a windows-subsystem process) therefore makes every
> plugin invocation open a visible console window, and a caller can't cancel or time out a plugin that is waiting for hardware. Would you accept an option such as
> `Client.Command func(name string, args ...string) *exec.Cmd` (or `ClientUI.Cmd`) letting the application set `SysProcAttr{HideWindow: true, CreationFlags: CREATE_NO_WINDOW}`
> and an `exec.CommandContext`? The default behaviour would stay unchanged.

Fallback if the flashing is unacceptable on real hardware (not implemented, untestable here): allocate a hidden console at startup (`AllocConsole` then `ShowWindow(GetConsoleWindow(), SW_HIDE)`); children inherit it and don't open their own.
