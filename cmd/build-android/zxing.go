package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// Public build-only input, pinned and verified; no Play Services / Gradle runtime.
const zxingVersion = "3.5.4"
const zxingSHA256 = "71de5d89341b5fcf5dd89da7f44e84d825d0e084cdf3ec77c9abe26b0f0ceb13"

// Chinese mirrors serve CI runners with shared egress; Maven Central itself stays as the last resort.
var zxingTargetsFn = func() []string {
	path := "com/google/zxing/core/" + zxingVersion + "/core-" + zxingVersion + ".jar"
	return []string{
		"https://maven.aliyun.com/repository/central/" + path,
		"https://repo.huaweicloud.com/repository/maven/" + path,
		"https://mirrors.cloud.tencent.com/nexus/repository/maven-public/" + path,
		"https://repo.maven.apache.org/maven2/" + path,
	}
}
var zxingRetryDelay = 5 * time.Second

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
	data, err := downloadZxingJar(valid)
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

// Mirrors are checksum-pinned so a tampered or truncated mirror response is rejected;
// every mirror gets its own retry round for the rate limits that hit shared CI egress.
func downloadZxingJar(valid func([]byte) bool) ([]byte, error) {
	client := http.Client{Timeout: 90 * time.Second}
	var lastErr error
	for _, target := range zxingTargetsFn() {
		host := target
		if parsed, e := url.Parse(target); e == nil {
			host = parsed.Host
		}
		for attempt, delay := 1, zxingRetryDelay; attempt <= 3; attempt++ {
			response, err := client.Get(target)
			if err != nil {
				lastErr = fmt.Errorf("%s: %w", host, err)
			} else if response.StatusCode != http.StatusOK {
				status := response.StatusCode
				response.Body.Close()
				lastErr = fmt.Errorf("%s: HTTP %d", host, status)
				if status != http.StatusTooManyRequests && status < 500 {
					break // definitive answer from this mirror; try the next one immediately
				}
			} else {
				data, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
				response.Body.Close()
				if readErr != nil {
					lastErr = fmt.Errorf("%s: %w", host, readErr)
				} else if !valid(data) {
					lastErr = fmt.Errorf("%s: checksum mismatch", host)
					break // bad content: try the next mirror
				} else {
					return data, nil
				}
			}
			if attempt == 3 {
				break // exhausted this mirror
			}
			time.Sleep(delay)
			delay += 2 * zxingRetryDelay
		}
	}
	return nil, fmt.Errorf("download ZXing: %w (all mirrors failed)", lastErr)
}
