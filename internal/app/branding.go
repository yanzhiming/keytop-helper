package app

import (
	"bytes"
	"os"
	"path/filepath"
)

func brandIconFile(root string) (string, error) {
	data, err := assets.ReadFile("dist/app-icon.png")
	if err != nil {
		return "", err
	}
	file := filepath.Join(root, "cache", "icons", "keytop-helper.png")
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, data) {
		return file, nil
	}
	return file, atomicWrite(file, data)
}
