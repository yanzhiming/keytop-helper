package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cnb.cool/yanzhiming/keytop-helper/internal/release"
)

func webUpdateFixture(t *testing.T) (*webUpdateChecker, *atomic.Int32) {
	t.Helper()
	count := &atomic.Int32{}
	m := release.Manifest{Schema: 1, Version: "1.2.10"}
	for _, os := range []string{"windows", "darwin", "linux", "android"} {
		for _, arch := range []string{"amd64", "arm64"} {
			kind := "portable"
			if os == "windows" {
				kind = "installer"
			}
			if os == "android" {
				kind = "apk"
			}
			m.Files = append(m.Files, release.Asset{OS: os, Arch: arch, Kind: kind, Name: release.FileName(os, arch, kind), Size: 1024, SHA256: strings.Repeat("a", 64)})
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		check(t, strings.Contains(r.URL.Path, "latest/download/update.json"), "checker downloaded an application", r.URL.Path)
		check(t, r.Header.Get("Authorization") == "", "private credential attached to release request")
		count.Add(1)
		_ = json.NewEncoder(w).Encode(m)
	}))
	t.Cleanup(server.Close)
	u := newWebUpdateChecker("1.2.9", "linux", "amd64")
	u.base = server.URL
	u.client = server.Client()
	return u, count
}
func TestWebUpdatesSelectExactPlatformAndArchitecture(t *testing.T) {
	for _, os := range []string{"windows", "darwin", "linux", "android"} {
		for _, arch := range []string{"amd64", "arm64"} {
			t.Run(os+"/"+arch, func(t *testing.T) {
				u, count := webUpdateFixture(t)
				u.os = os
				u.arch = arch
				r := u.check(context.Background(), false)
				check(t, r["ok"] == true && r["available"] == true && r["latestVersion"] == "1.2.10", r)
				kind := "portable"
				if os == "windows" {
					kind = "installer"
				}
				if os == "android" {
					kind = "apk"
				}
				check(t, r["fileName"] == release.FileName(os, arch, kind), "wrong update target", r)
				check(t, s(r["downloadUrl"]) == release.Repository+"/-/releases/download/v1.2.10/"+release.FileName(os, arch, kind), "untrusted URL", r)
				check(t, count.Load() == 1, "unexpected download")
			})
		}
	}
}
func TestWebUpdatesCoalesceAndRateLimitChecks(t *testing.T) {
	u, count := webUpdateFixture(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); r := u.check(context.Background(), false); check(t, r["ok"] == true, r) }()
	}
	wg.Wait()
	check(t, count.Load() == 1, "checks not coalesced")
	_ = u.check(context.Background(), true)
	check(t, count.Load() == 1, "manual check flooded upstream")
	u.checked = time.Now().Add(-61 * time.Second)
	_ = u.check(context.Background(), false)
	check(t, count.Load() == 1, "automatic cache expired early")
	r := u.check(context.Background(), true)
	check(t, count.Load() == 2, "manual refresh did not fetch")
	r["latestVersion"] = "invalid"
	check(t, u.check(context.Background(), false)["latestVersion"] == "1.2.10", "cached state exposed for mutation")
}
func TestWebUpdatesIgnoreDowngradesAndMissingPlatform(t *testing.T) {
	for _, current := range []string{"1.2.10", "1.3.0"} {
		u, _ := webUpdateFixture(t)
		u.current = current
		r := u.check(context.Background(), false)
		check(t, r["ok"] == true && r["available"] == false, "downgrade or duplicate offered", r)
	}
	u, _ := webUpdateFixture(t)
	u.os = "ios"
	r := u.check(context.Background(), false)
	check(t, r["ok"] == true && r["supported"] == false && r["available"] == false && r["downloadUrl"] == nil, "unsupported target offered", r)
}
func TestWebUpdatesFailureAndOriginGuardDoNotChangeConfig(t *testing.T) {
	a, _, _ := fixture(t)
	before, _ := json.Marshal(a.cfg)
	u, count := webUpdateFixture(t)
	a.webUpdates = u
	for _, origin := range []string{"https://untrusted.example", "http://127.0.0.1:8721"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8721/api/updates/check", nil)
		req.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		a.handler().ServeHTTP(response, req)
		if strings.Contains(origin, "untrusted") {
			check(t, response.Code == 403 && count.Load() == 0, "cross-origin update check allowed")
		} else {
			check(t, response.Code == 200 && response.Header().Get("Cache-Control") == "no-store", "bad response")
		}
	}
	after, _ := json.Marshal(a.cfg)
	check(t, string(before) == string(after), "notice changed settings/update consent")
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"schema":1,"version":"1.2.11","files":[]}`))
	}))
	defer bad.Close()
	u.base = bad.URL
	u.checked = time.Now().Add(-7 * time.Hour)
	r := u.check(context.Background(), false)
	check(t, r["ok"] == false && r["available"] == false && r["downloadUrl"] == nil, "invalid manifest offered", r)
	check(t, u.ttl == time.Minute, "transient failure cached too long")
}
