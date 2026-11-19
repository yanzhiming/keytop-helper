package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"cnb.cool/yanzhiming/keytop-helper/internal/release"
)

func updaterFixture(t *testing.T, payload []byte, mutate func(*release.Manifest)) (*Updater, *atomic.Int32, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	app, _, _ := fixture(t)
	digest := sha256.Sum256(payload)
	manifest := release.Manifest{Schema: 1, Version: "1.2.1", Files: []release.Asset{{OS: "windows", Arch: "amd64", Kind: "installer", Name: release.FileName("windows", "amd64", "installer"), Size: int64(len(payload)), SHA256: hex.EncodeToString(digest[:])}}}
	if mutate != nil {
		mutate(&manifest)
	}
	checks, downloads, installs := &atomic.Int32{}, &atomic.Int32{}, &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "latest/download/update.json") {
			checks.Add(1)
			_ = json.NewEncoder(w).Encode(manifest)
			return
		}
		downloads.Add(1)
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)
	service := newService(app.root, app.logger)
	service.app = app
	updater := newUpdater(service, filepath.Join(app.root, "program", "parking-ledger.exe"), "1.2.0", func() {})
	updater.base = server.URL
	updater.client = server.Client()
	updater.targetOS = "windows"
	updater.targetArch = "amd64"
	updater.state.CanInstall = true
	updater.install = func(file, dir, root string) error {
		b, e := os.ReadFile(file)
		if e != nil || string(b) != string(payload) || root != app.root {
			t.Error("bad installer or data root", e)
		}
		installs.Add(1)
		return nil
	}
	return updater, checks, downloads, installs
}
func TestUpdaterDefaultOffAndManualInstallRequireVerifiedPackage(t *testing.T) {
	u, checks, downloads, installs := updaterFixture(t, []byte("MZ-test-installer"), nil)
	u.run(context.Background(), true, false)
	check(t, checks.Load() == 0 && downloads.Load() == 0, "automatic update without opt-in")
	u.run(context.Background(), false, false)
	check(t, checks.Load() == 1 && downloads.Load() == 0 && u.snapshot().Available, "check must not install", u.snapshot())
	exited := false
	u.exit = func() { exited = true }
	u.run(context.Background(), false, true)
	check(t, installs.Load() == 1 && exited && downloads.Load() == 1, "manual update", u.snapshot())
	files, _ := filepath.Glob(filepath.Join(u.service.root, "cache", "updates", "*.exe"))
	check(t, len(files) == 1, "installer must remain available to child")
}
func TestUpdaterRejectsCorruptTruncatedOrNonExecutablePayload(t *testing.T) {
	for _, test := range []struct {
		payload string
		change  func(*release.Manifest)
	}{{"MZ-test", func(m *release.Manifest) { m.Files[0].SHA256 = strings.Repeat("0", 64) }}, {"MZ-test", func(m *release.Manifest) { m.Files[0].Size++ }}, {"not-executable", nil}} {
		u, _, _, installs := updaterFixture(t, []byte(test.payload), test.change)
		u.run(context.Background(), false, false)
		u.run(context.Background(), false, true)
		check(t, installs.Load() == 0 && !u.snapshot().Busy, u.snapshot())
		files, _ := filepath.Glob(filepath.Join(u.service.root, "cache", "updates", "*.exe"))
		check(t, len(files) == 0, "failed download left executable")
	}
}
func TestUpdaterOptInPersistsAndAutoInstalls(t *testing.T) {
	u, _, _, installs := updaterFixture(t, []byte("MZ-test"), nil)
	check(t, u.setAutomatic(true) == nil, "enable updates")
	cfg, e := loadConfig(u.service.root)
	check(t, e == nil && cfg.Updates.Automatic, cfg.Updates, e)
	u.run(context.Background(), true, false)
	check(t, installs.Load() == 1, "opted-in update did not install", u.snapshot())
	check(t, u.setAutomatic(false) == nil, "disable updates")
	cfg, e = loadConfig(u.service.root)
	check(t, e == nil && !cfg.Updates.Automatic, cfg.Updates, e)
}
func TestUpdaterPreferenceWriteFailureDoesNotEnableAutomaticUpdates(t *testing.T) {
	u, _, _, _ := updaterFixture(t, []byte("MZ-test"), nil)
	check(t, os.Mkdir(filepath.Join(u.service.root, "settings.json"), 0700) == nil, "create blocker")
	check(t, u.setAutomatic(true) != nil && !u.snapshot().Auto, "failed preference write enabled updates")
}
func TestUpdaterRejectsHTTPSDowngrade(t *testing.T) {
	app, _, _ := fixture(t)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("HTTP redirect followed") }))
	defer target.Close()
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer source.Close()
	u := newUpdater(newService(app.root, app.logger), "program", "1.2.0", func() {})
	u.client.Transport = source.Client().Transport
	_, e := u.request(context.Background(), source.URL, 1000)
	check(t, e != nil, "insecure redirect accepted")
}

type updateRoundTrip func(*http.Request) (*http.Response, error)

func (f updateRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestUpdaterRevokedConsentDuringDownloadNeverExecutes(t *testing.T) {
	u, _, downloads, installs := updaterFixture(t, []byte("MZ-test"), nil)
	check(t, u.setAutomatic(true) == nil, "enable")
	transport := u.client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	u.client.Transport = updateRoundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".exe") {
			if e := u.setAutomatic(false); e != nil {
				t.Error(e)
			}
		}
		return transport.RoundTrip(r)
	})
	u.run(context.Background(), true, false)
	check(t, downloads.Load() == 1 && installs.Load() == 0 && !u.snapshot().Auto, u.snapshot())
}
func TestUpdaterDoesNotInstallWhileApplicationIsClosing(t *testing.T) {
	u, _, _, installs := updaterFixture(t, []byte("MZ-test"), nil)
	u.run(context.Background(), false, false)
	u.service.closing.Store(true)
	u.run(context.Background(), false, true)
	check(t, installs.Load() == 0, "installed during unrelated quit")
}
