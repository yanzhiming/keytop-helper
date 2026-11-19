package app

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"

	"cnb.cool/yanzhiming/keytop-helper/internal/release"
)

// Version checks never download/install an application or alter updater consent.
// A per-service cache coalesces requests from multiple tabs and mobile foreground events.
type webUpdateChecker struct {
	mu                      sync.Mutex
	current, os, arch, base string
	client                  *http.Client
	result                  M
	checked                 time.Time
	ttl                     time.Duration
}

func newWebUpdateChecker(current, os, arch string) *webUpdateChecker {
	return &webUpdateChecker{current: current, os: os, arch: arch, base: release.Repository, client: updateHTTPClient(12 * time.Second)}
}
func (u *webUpdateChecker) check(ctx context.Context, force bool) M {
	u.mu.Lock()
	defer u.mu.Unlock()
	ttl := u.ttl
	if force && ttl > time.Minute {
		ttl = time.Minute
	}
	if u.result != nil && time.Since(u.checked) < ttl {
		return clone(u.result)
	}
	result := M{"currentVersion": u.current, "platform": u.os, "arch": u.arch, "downloadPage": "https://kthelper.atour.life", "available": false}
	data, err := requestUpdate(ctx, u.client, u.current, u.base+"/-/releases/latest/download/update.json?t="+fmt.Sprint(time.Now().Unix()), 64<<10)
	var manifest release.Manifest
	if err == nil {
		manifest, err = release.Parse(data)
	}
	u.ttl = 6 * time.Hour
	if err != nil {
		result["ok"] = false
		result["code"] = "UPDATE_CHECK_FAILED"
		result["message"] = err.Error()
		u.ttl = time.Minute
	} else {
		result["ok"] = true
		result["latestVersion"] = manifest.Version
		result["releaseUrl"] = release.Repository + "/-/releases/tag/v" + manifest.Version
		asset, found := manifest.Select(u.os, u.arch)
		result["supported"] = found
		if found {
			result["available"] = release.Newer(manifest.Version, u.current)
			result["downloadUrl"] = manifest.AssetURL(release.Repository, asset)
			result["fileName"] = asset.Name
			result["kind"] = asset.Kind
		}
	}
	u.checked = time.Now()
	result["checkedAt"] = u.checked.UTC().Format(time.RFC3339)
	u.result = result
	return clone(result)
}
func runtimeWebUpdates() *webUpdateChecker {
	return newWebUpdateChecker(version, runtime.GOOS, runtime.GOARCH)
}
