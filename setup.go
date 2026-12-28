//go:build windows

package main

// PanesSetup.exe is this same program under another name. It installs for the current user only, without admin rights.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Panes`

func installDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Panes") }

func shortcuts() []string {
	out := []string{}
	for _, f := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_Programs} {
		if d, err := windows.KnownFolderPath(f, 0); err == nil { // also right when OneDrive holds the desktop
			out = append(out, filepath.Join(d, "Panes.lnk"))
		}
	}
	return out
}

func setup(remove, quiet bool) {
	say := func(t string, flags uintptr) uintptr {
		if quiet {
			fmt.Println(t)
			return 6
		}
		return box(0, t, flags)
	}
	if remove {
		if say("Remove Panes from this computer?", 0x4|0x20) != 6 {
			return
		}
		if err := uninstall(); err != nil {
			say("Panes could not be removed completely:\n\n"+err.Error(), 0x10)
			return
		}
		say("Panes was removed.", 0x40)
		return
	}
	if say("Install Panes?\n\nIt adds an icon to your desktop and to the Start menu.", 0x4|0x20) != 6 {
		return
	}
	exe, err := install()
	if err != nil {
		say("Panes could not be installed:\n\n"+err.Error(), 0x10)
		os.Exit(1)
	}
	if say("Panes is installed. If it was already open, close it and open it again to get this version.\n\nOpen Panes now?", 0x4|0x40) == 6 && !quiet {
		openOutside(exe)
	}
}

func install() (string, error) {
	me, err := os.Executable()
	if err != nil {
		return "", err
	}
	return installFrom(me)
}

func installFrom(me string) (string, error) {
	dir := installDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	exe := filepath.Join(dir, "Panes.exe")
	if err := copyFile(me, exe+".new"); err != nil {
		return "", err
	}
	if fileVersion(exe+".new") == "" {
		return "", errors.New("the new version is not complete yet, try again in a moment")
	}
	// Windows lets a running program be renamed, not overwritten or deleted. Older copies may still run (the window, or
	// the helper that Claude started), so every replaced copy gets a name of its own and is removed when it is free.
	cleanOld(exe)
	old := fmt.Sprintf("%s.%d.old", exe, time.Now().UnixNano())
	if _, err := os.Stat(exe); err == nil {
		if err := os.Rename(exe, old); err != nil {
			return "", err
		}
	}
	if err := os.Rename(exe+".new", exe); err != nil {
		os.Rename(old, exe)
		return "", err
	}
	cleanOld(exe)
	if self, err := filepath.Abs(me); err == nil && !strings.EqualFold(self, exe) && !strings.HasPrefix(strings.ToLower(self), strings.ToLower(filepath.Dir(statePath()))) {
		os.WriteFile(filepath.Join(filepath.Dir(statePath()), "first.txt"), []byte(filepath.Dir(filepath.Dir(self))), 0o644)
		os.WriteFile(sourceFile(), []byte(self), 0o644)
	}
	for _, l := range shortcuts() {
		if err := makeShortcut(l, exe, dir); err != nil {
			return "", fmt.Errorf("shortcut %s: %w", l, err)
		}
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	for n, v := range map[string]string{"DisplayName": "Panes", "DisplayVersion": version, "DisplayIcon": exe, "InstallLocation": dir, "UninstallString": `"` + exe + `" --uninstall`} {
		if err := k.SetStringValue(n, v); err != nil {
			return "", err
		}
	}
	k.SetDWordValue("NoModify", 1)
	k.SetDWordValue("NoRepair", 1)
	for _, d := range claudeFolders() { // if Claude was already connected to an older copy, point it here
		editServer(filepath.Join(d, "claude_desktop_config.json"), exe, true)
	}
	return exe, nil
}

// cleanOld removes replaced copies that no longer run.
func cleanOld(exe string) {
	m, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "Panes.exe*.old"))
	for _, f := range m {
		os.Remove(f)
	}
}

func uninstall() error {
	var errs []error
	for _, l := range shortcuts() {
		if err := os.Remove(l); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	for _, d := range claudeFolders() {
		editServer(filepath.Join(d, "claude_desktop_config.json"), "", true)
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && err != registry.ErrNotExist {
		errs = append(errs, err)
	}
	// This program is inside the folder, so a helper removes its file shortly after it has ended.
	dir := installDir()
	c := exec.Command("cmd.exe")
	c.Dir = os.TempDir()
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CmdLine: `cmd.exe /c "ping -n 4 127.0.0.1 >nul & del /q "` + dir + `\Panes.exe*" & rmdir "` + dir + `""`}
	if err := c.Start(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func copyFile(from, to string) error {
	a, err := os.Open(from)
	if err != nil {
		return err
	}
	defer a.Close()
	b, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(b, a); err != nil {
		b.Close()
		return err
	}
	return b.Close()
}

// makeShortcut uses the Windows shell's own shortcut object (IShellLinkW and IPersistFile).
func makeShortcut(link, target, dir string) error {
	windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	defer windows.CoUninitialize()
	clsid, _ := windows.GUIDFromString("{00021401-0000-0000-C000-000000000046}")
	iLink, _ := windows.GUIDFromString("{000214F9-0000-0000-C000-000000000046}")
	iFile, _ := windows.GUIDFromString("{0000010B-0000-0000-C000-000000000046}")
	type obj struct{ v *[32]uintptr }
	var l, f *obj
	hr := func(r uintptr) error {
		if int32(r) < 0 {
			return fmt.Errorf("error 0x%08x", uint32(r))
		}
		return nil
	}
	call := func(o *obj, n int, a ...uintptr) error {
		r, _, _ := syscall.SyscallN(o.v[n], append([]uintptr{uintptr(unsafe.Pointer(o))}, a...)...)
		return hr(r)
	}
	str := func(s string) uintptr {
		p, _ := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
		return uintptr(unsafe.Pointer(p))
	}
	r, _, _ := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iLink)), uintptr(unsafe.Pointer(&l)))
	if err := hr(r); err != nil {
		return err
	}
	defer call(l, 2)
	for _, e := range []error{call(l, 20, str(target)), call(l, 9, str(dir)), call(l, 7, str("PowerShell panes side by side")), call(l, 17, str(target), 0), call(l, 0, uintptr(unsafe.Pointer(&iFile)), uintptr(unsafe.Pointer(&f)))} {
		if e != nil {
			return e
		}
	}
	defer call(f, 2)
	return call(f, 6, str(link), 1)
}
