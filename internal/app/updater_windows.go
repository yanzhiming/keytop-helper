//go:build windows

package app

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func updaterCanInstall(exe string) bool {
	data, e := os.ReadFile(filepath.Join(filepath.Dir(exe), ".keytop-install"))
	return e == nil && strings.HasPrefix(string(data), "KeytopHelper installer v1")
}
func launchUpdateInstaller(installer, dir, root string) error {
	cmd := exec.Command(installer)
	cmd.Env = append(os.Environ(), "KEYTOP_UPDATE_ROOT="+root+`\.`, "KEYTOP_UPDATE_PARENT="+strconv.Itoa(os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP, CmdLine: windows.ComposeCommandLine([]string{installer, "/S", "/KEYTOP-UPDATE"}) + " /D=" + dir}
	if e := cmd.Start(); e != nil {
		return e
	}
	go cmd.Wait()
	return nil
}
