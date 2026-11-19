//go:build linux && !android

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Wayland taskbars identify icons through the matching desktop entry.
func installLinuxDesktopIcon(exe, root, icon string) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return
		}
		base = filepath.Join(home, ".local", "share")
	}
	quote := func(value string) string {
		value = strings.ReplaceAll(value, "%", "%%")
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", "\\$").Replace(value) + `"`
	}
	entry := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=科拓酒店停车台账助手\nExec=%s --data-dir %s\nIcon=%s\nStartupWMClass=life.atour.kthelper\nTerminal=false\nCategories=Office;Utility;\n", quote(exe), quote(root), icon)
	_ = atomicWrite(filepath.Join(base, "applications", "life.atour.kthelper.desktop"), []byte(entry))
}
