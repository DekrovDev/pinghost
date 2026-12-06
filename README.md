# PinGhost

Lightweight native Windows utility for **Always-on-Top pinning**, **per-window opacity**, and **Ghost click-through mode** — in a single Go + Win32 binary with zero Electron, .NET, or AutoHotkey dependencies.

> Part of the Dekrov utilities collection — [links.dekrov.com](https://links.dekrov.com)

## Why PinGhost?

On Windows, getting **Always-on-Top + adjustable opacity + click-through** on any real window usually means installing a 300 MB suite (PowerToys, which lacks opacity and click-through), running AutoHotkey scripts, or paying for freemium tools. PinGhost is a single standalone `.exe` (~2.6 MB) styled with the same dark matte Ghost UI aesthetic as [DekShot](https://github.com/DekrovDev/dekshot).

## Features

- **Pin (Always-on-Top):** Toggle `HWND_TOPMOST` on any window (`Ctrl+Alt+T`).
- **Ghost Mode (Click-Through):** Toggle `WS_EX_TRANSPARENT` + translucent opacity (`Ctrl+Alt+G`) so mouse clicks and scroll pass straight through the window to whatever is underneath — ideal for tracing designs, watching video, or keeping reference notes visible while coding.
- **Per-Window Opacity (`15%–100%`):** Adjust smoothly with `Ctrl+Alt+Up` / `Ctrl+Alt+Down` or the floating capsule buttons.
- **Clickable Ghost Capsule & Hairline Border:** A crisp `1px` border and a clickable `− | 65% | + | Ghost | ×` capsule float above the window so you can always adjust opacity or turn off click-through with your mouse.
- **Safe Auto-Restore:** Tracks every modified window's original `GWL_EXSTYLE` and `TOPMOST` state and restores all windows on `Ctrl+Alt+R` or exit. Protected system windows (`Progman`, `WorkerW`, `Shell_TrayWnd`) are never altered.
- **CLI Mode (`pinghost-debug.exe`):** Scriptable `--list`, `--pin`, `--unpin`, `--target`, `--opacity`, `--ghost`, and `--restore-all`.

## Default Hotkeys

| Shortcut | Action |
| :--- | :--- |
| `Ctrl+Alt+T` | Toggle Always-on-Top on active window |
| `Ctrl+Alt+G` | Toggle Ghost (Click-Through + opacity) |
| `Ctrl+Alt+Up` / `Down` | Increase / decrease opacity (`10%` step) |
| `Ctrl+Alt+R` | Restore all pinned/ghosted windows |

All hotkeys, default Ghost opacity (`65%`), border, and capsule visibility can be configured in `%APPDATA%\pinghost\config.json` or via the tray menu.

## Install

- **One-click download (Windows x64):** [Download `pinghost.exe`](https://github.com/DekrovDev/pinghost/releases/latest/download/pinghost.exe) — portable single executable, no Go or installer required.
- Browse all builds on the [Releases](https://github.com/DekrovDev/pinghost/releases) page.

## Build from Source

```powershell
go build -ldflags="-H windowsgui -s -w" -o pinghost.exe .
go build -o pinghost-debug.exe .
```

## License

MIT
