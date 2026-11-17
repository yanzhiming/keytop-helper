//go:build windows

package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"path/filepath"
	"unsafe"
)

var user32 = windows.NewLazySystemDLL("user32.dll")
var shell32 = windows.NewLazySystemDLL("shell32.dll")

func utf16(v string) *uint16 { p, _ := windows.UTF16PtrFromString(v); return p }
func replaceFile(src, dst string) error {
	return windows.MoveFileEx(utf16(src), utf16(dst), windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func lockRoot(root string) (func(), error) {
	h, e := windows.CreateFile(utf16(filepath.Join(root, ".parking-ledger.lock")), windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, e
	}
	return func() { _ = windows.CloseHandle(h) }, nil
}
func openURL(target string) error {
	v, _, e := shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16(target))), 0, 0, 1)
	if v <= 32 {
		return fmt.Errorf("ShellExecuteW: %d (%v)", v, e)
	}
	return nil
}
func showError(message string) {
	_, _, _ = user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(utf16(message))), uintptr(unsafe.Pointer(utf16("科拓酒店停车台账助手"))), 0x10)
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostartEnabled() (bool, error) {
	key, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if e == registry.ErrNotExist {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	defer key.Close()
	_, _, e = key.GetStringValue("ParkingLedger")
	if e == registry.ErrNotExist {
		return false, nil
	}
	return e == nil, e
}
func setAutostart(enabled bool, exe, root string) error {
	key, _, e := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer key.Close()
	if !enabled {
		e = key.DeleteValue("ParkingLedger")
		if e == registry.ErrNotExist {
			return nil
		}
		return e
	}
	line := windows.ComposeCommandLine([]string{exe, "--data-dir", root, "--no-browser", "--start-minimized"})
	return key.SetStringValue("ParkingLedger", line)
}
