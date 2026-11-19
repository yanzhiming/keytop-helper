//go:build linux || darwin

package app

import (
	"encoding/xml"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func replaceFile(src, dst string) error { return os.Rename(src, dst) }
func lockRoot(root string) (func(), error) {
	f, e := os.OpenFile(filepath.Join(root, ".parking-ledger.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		f.Close()
		return nil, e
	}
	return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close() }, nil
}
func openURL(target string) error {
	command := "xdg-open"
	if runtime.GOOS == "darwin" {
		command = "open"
	}
	cmd := exec.Command(command, target)
	if e := cmd.Start(); e != nil {
		return e
	}
	go cmd.Wait()
	return nil
}
func showError(string) {}

func showExistingControl(string) bool { return false }

func autostartPath() (string, error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return "", e
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "LaunchAgents", "cn.parking-ledger.plist"), nil
	}
	cfg, e := os.UserConfigDir()
	return filepath.Join(cfg, "autostart", "parking-ledger.desktop"), e
}
func autostartEnabled() (bool, error) {
	p, e := autostartPath()
	if e != nil {
		return false, e
	}
	_, e = os.Stat(p)
	if os.IsNotExist(e) {
		return false, nil
	}
	return e == nil, e
}
func setAutostart(enabled bool, exe, root string) error {
	p, e := autostartPath()
	if e != nil {
		return e
	}
	if !enabled {
		e = os.Remove(p)
		if os.IsNotExist(e) {
			return nil
		}
		return e
	}
	var content string
	if runtime.GOOS == "darwin" {
		escape := func(v string) string { var b strings.Builder; _ = xml.EscapeText(&b, []byte(v)); return b.String() }
		content = `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict><key>Label</key><string>cn.parking-ledger</string><key>ProgramArguments</key><array><string>` + escape(exe) + `</string><string>--data-dir</string><string>` + escape(root) + `</string><string>--no-browser</string><string>--start-minimized</string></array><key>RunAtLoad</key><true/></dict></plist>`
	} else {
		quote := func(v string) string {
			v = strings.ReplaceAll(v, "%", "%%")
			r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "`", "\\`", "$", "\\$")
			return `"` + r.Replace(v) + `"`
		}
		content = fmt.Sprintf("[Desktop Entry]\nType=Application\nName=科拓酒店停车台账助手\nExec=%s --data-dir %s --no-browser --start-minimized\nTerminal=false\nX-GNOME-Autostart-enabled=true\n", quote(exe), quote(root))
	}
	return atomicWrite(p, []byte(content))
}
