# Panes

Several PowerShell windows side by side in one tidy Windows app, with a folder explorer that starts your scripts.

- Halves, thirds, four-way and more. Drag the dividers, drag a title to swap panes.
- Double-click a `.bat`, `.cmd`, `.ps1`, `.py` or `.exe` to run it in a pane.
- Every pane shows its id, such as `p3`, which is what agents call it. Right-click it in the list or on its title for details, renaming and more.
- Remembers your setup. Nothing starts by itself.
- Claude can look at your panes, or control them, through local MCP. Off until you switch it on.

## Install

Download `PanesSetup.exe` from the [latest release](../../releases/latest) and run it. It installs for your user only, without admin rights. The app is not code-signed, so Windows may warn you first. It needs Windows 10 or 11 (64-bit) with the Microsoft Edge WebView2 Runtime, which Windows 11 includes.

Panes checks this repository for new releases and shows an **Update** button. It never updates without your click.

## Agents and the activity log

Agents reach Panes through local MCP. The **Agents** button decides what they may do: nothing, look, or look and control.

The list button next to it shows which agents connected, when, and what each one asked for, including the exact text it typed and requests that were refused. The full log is in `%LOCALAPPDATA%\Panes\activity`, one JSON line per event, one file per month. It stays on your computer and is never deleted by Panes.

- A request is written down before it is carried out. If it cannot be written down, it is not carried out.
- The agent's name is what the agent says about itself; the program path comes from Windows.
- While Panes runs, other programs cannot change the current file. It is not proof against someone determined: an agent that may type commands acts as you.
- Typed text is kept as it is, so do not let agents type passwords.
- It covers what goes through Panes' MCP tools, not what a program does after it was started, and not other tools an agent may have.

## Build

    go build -trimpath -ldflags "-s -w -H windowsgui" -o PanesSetup.exe .

Started under a name containing "setup", the program installs itself. Libraries are included in `third`.

## Release

Change the version in `update.go`, `app.rc` and `app.manifest`, rebuild the resource file, then push a tag:

    x86_64-w64-mingw32-windres -O coff -o rsrc_windows_amd64.syso app.rc
    git tag v1.3.0 && git push origin v1.3.0
