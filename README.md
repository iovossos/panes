# Panes

Several PowerShell windows side by side in one tidy Windows app, with a folder explorer that starts your scripts.

- Halves, thirds, four-way and more. Drag the dividers, drag a title to swap panes.
- Double-click a `.bat`, `.cmd`, `.ps1`, `.py` or `.exe` to run it in a pane.
- Remembers your setup. Nothing starts by itself.
- Claude can look at your panes, or control them, through local MCP. Off until you switch it on.

## Install

Download `PanesSetup.exe` from the [latest release](../../releases/latest) and run it. It installs for your user only, without admin rights. The app is not code-signed, so Windows may warn you first. It needs Windows 10 or 11 (64-bit) with the Microsoft Edge WebView2 Runtime, which Windows 11 includes.

Panes checks this repository for new releases and shows an **Update** button. It never updates without your click.

## Build

    go build -trimpath -ldflags "-s -w -H windowsgui" -o PanesSetup.exe .

Started under a name containing "setup", the program installs itself. Libraries are included in `third`.

## Release

Change the version in `update.go`, `app.rc` and `app.manifest`, rebuild the resource file, then push a tag:

    x86_64-w64-mingw32-windres -O coff -o rsrc_windows_amd64.syso app.rc
    git tag v1.3.0 && git push origin v1.3.0
