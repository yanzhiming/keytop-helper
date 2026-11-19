package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Public build-only input, pinned and verified; no Play Services / Gradle runtime.
const zxingVersion = "3.5.4"
const zxingSHA256 = "71de5d89341b5fcf5dd89da7f44e84d825d0e084cdf3ec77c9abe26b0f0ceb13"

func zxingCore() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "keytop-android-sdk", "java")
	path := filepath.Join(dir, "zxing-core-"+zxingVersion+".jar")
	valid := func(data []byte) bool { return fmt.Sprintf("%x", sha256.Sum256(data)) == zxingSHA256 }
	if data, e := os.ReadFile(path); e == nil && valid(data) {
		return path, nil
	}
	client := http.Client{Timeout: 90 * time.Second}
	response, err := client.Get("https://repo.maven.apache.org/maven2/com/google/zxing/core/" + zxingVersion + "/core-" + zxingVersion + ".jar")
	if err != nil {
		return "", fmt.Errorf("download ZXing: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return "", fmt.Errorf("download ZXing: HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if !valid(data) {
		return "", fmt.Errorf("ZXing checksum mismatch")
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	temp, err := os.CreateTemp(dir, "zxing-*.jar")
	if err != nil {
		return "", err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	closeErr := temp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err = os.Rename(temp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}
