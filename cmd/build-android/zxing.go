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
	data, err := downloadZxingJar()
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

// Maven Central throttles bursty CI runners (HTTP 429); back off and retry transient failures.
func downloadZxingJar() ([]byte, error) {
	client := http.Client{Timeout: 90 * time.Second}
	target := "https://repo.maven.apache.org/maven2/com/google/zxing/core/" + zxingVersion + "/core-" + zxingVersion + ".jar"
	for attempt, delay := 1, 10*time.Second; ; attempt++ {
		response, err := client.Get(target)
		if err != nil {
			if attempt >= 5 {
				return nil, fmt.Errorf("download ZXing: %w", err)
			}
		} else if response.StatusCode == 200 {
			data, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
			response.Body.Close()
			return data, readErr
		} else {
			status := response.StatusCode
			response.Body.Close()
			if status != http.StatusTooManyRequests && status < 500 {
				return nil, fmt.Errorf("download ZXing: HTTP %d", status)
			}
			if attempt >= 5 {
				return nil, fmt.Errorf("download ZXing: HTTP %d after %d attempts", status, attempt)
			}
		}
		time.Sleep(delay)
		delay += 20 * time.Second
	}
}
