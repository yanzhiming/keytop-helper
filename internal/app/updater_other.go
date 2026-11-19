//go:build !windows

package app

import "fmt"

func updaterCanInstall(string) bool { return false }
func launchUpdateInstaller(string, string, string) error {
	return fmt.Errorf("此平台请手动下载安装包")
}
