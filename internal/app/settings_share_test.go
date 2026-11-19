package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func shareFixture(t *testing.T) (*App, string) {
	t.Helper()
	a, _, _ := fixture(t)
	a.cfg.Keytop.Password = "parking-private-password"
	a.cfg.Feishu = FeishuConfig{Enabled: true, AppID: "cli_test", AppSecret: "feishu-private-secret", AppToken: "base_test", TableID: "tbl_test", FieldMap: defaultConfig().Feishu.FieldMap}
	r, err := a.createConfigShare("share-password")
	check(t, err == nil && r["ok"] == true, r, err)
	return a, s(r["qr"])
}
func unconfiguredShareTarget(t *testing.T) *App {
	t.Helper()
	a, _, _ := fixture(t)
	a.cfg.Keytop = defaultConfig().Keytop
	return a
}
func TestConfigSharePortableEncryptedFirstSetup(t *testing.T) {
	source, qr := shareFixture(t)
	check(t, len(qr) <= configShareMax, "QR too large", len(qr))
	for _, secret := range []string{"parking-private-password", "feishu-private-secret", "tester"} {
		check(t, !strings.Contains(qr, secret), "plaintext leaked")
	}
	p, err := openConfigShare(qr, "share-password")
	check(t, err == nil, err)
	encoded, _ := json.Marshal(p)
	var top map[string]any
	check(t, json.Unmarshal(encoded, &top) == nil, "invalid payload")
	for _, field := range []string{"staff", "ui", "port", "updates", "labels", "records"} {
		_, exists := top[field]
		check(t, !exists, "unrequested settings shared", field)
	}
	second, err := source.createConfigShare("share-password")
	check(t, err == nil && s(second["qr"]) != qr, "nonce must be fresh")
	target := unconfiguredShareTarget(t)
	target.cfg.Port = 9876
	target.cfg.UI.Title = "本机标题"
	target.cfg.Updates.Automatic = true
	saved := sample(nil)
	mustSave(t, target, saved, false)
	before, _ := json.Marshal(target.cfg)
	preview, err := target.inspectConfigShare(qr, "share-password")
	check(t, err == nil && preview["ok"] == true, preview, err)
	after, _ := json.Marshal(target.cfg)
	check(t, bytes.Equal(before, after), "preview wrote config")
	exposed, _ := json.Marshal(preview)
	check(t, !bytes.Contains(exposed, []byte("private")), "preview exposed secrets")
	result, err := target.importConfigShare(qr, "share-password", " 安卓值班员 ")
	check(t, err == nil && result["ok"] == true, result, err)
	c, err := loadConfig(target.root)
	check(t, err == nil, err)
	check(t, c.Keytop.Password == source.cfg.Keytop.Password && c.Feishu.AppSecret == source.cfg.Feishu.AppSecret, "credentials changed")
	check(t, c.Staff[0] == "安卓值班员" && c.UI.Title == "本机标题" && c.Port == 9876 && c.Updates.Automatic, "unrelated settings changed")
	record, err := target.store.get(s(saved["localId"]))
	check(t, err == nil && record != nil, "ledger lost")
	result, err = target.importConfigShare(qr, "share-password", "覆盖")
	check(t, err == nil && result["ok"] == false, "configured device overwritten")
	check(t, target.cfg.Staff[0] == "安卓值班员", "staff overwritten")
}
func TestConfigShareRejectsInvalidExpiredOrBusyWithoutWriting(t *testing.T) {
	_, qr := shareFixture(t)
	payload, err := openConfigShare(qr, "share-password")
	check(t, err == nil, err)
	expired := payload
	expired.Expires = time.Now().Add(-time.Second).Unix()
	old, err := sealConfigShare(expired, "share-password")
	check(t, err == nil, err)
	future := payload
	future.Expires = time.Now().Add(time.Hour).Unix()
	far, err := sealConfigShare(future, "share-password")
	check(t, err == nil, err)
	invalid := payload
	invalid.Keytop.BaseURL = "file:///tmp/secret"
	bad, err := sealConfigShare(invalid, "share-password")
	check(t, err == nil, err)
	data, _ := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(qr, configSharePrefix))
	data[len(data)-1] ^= 1
	tampered := configSharePrefix + base64.RawURLEncoding.EncodeToString(data)
	for _, test := range []struct{ qr, password, staff string }{{qr, "wrong-password", "职员"}, {tampered, "share-password", "职员"}, {old, "share-password", "职员"}, {far, "share-password", "职员"}, {bad, "share-password", "职员"}, {"https://example.com", "share-password", "职员"}, {strings.Repeat("x", configShareMax+1), "share-password", "职员"}, {qr, "share-password", " "}} {
		target := unconfiguredShareTarget(t)
		before, _ := json.Marshal(target.cfg)
		r, err := target.importConfigShare(test.qr, test.password, test.staff)
		check(t, err == nil && r["ok"] == false, r, err)
		after, _ := json.Marshal(target.cfg)
		check(t, bytes.Equal(before, after), "invalid import changed settings")
	}
	target := unconfiguredShareTarget(t)
	target.active["pending"] = true
	r, err := target.importConfigShare(qr, "share-password", "职员")
	check(t, err == nil && r["ok"] == false && !configured(target.cfg), "active registration ignored")
	_, err = sealConfigShare(payload, "short")
	check(t, err != nil, "weak password allowed")
}
func TestConfigShareIncludesShardConnectionDirectory(t *testing.T) {
	a, _, f := shardFixture(t)
	a.cfg.Feishu = f.cfg
	state := f.routeSnapshot()
	state.Tables = append(state.Tables, feishuTable{ID: "tbl_second", Name: "第二张表", Written: true})
	state.Active = "tbl_second"
	check(t, f.saveRoute(state) == nil, "save route")
	r, err := a.createConfigShare("share-password")
	check(t, err == nil && r["ok"] == true, r, err)
	target := unconfiguredShareTarget(t)
	r, err = target.importConfigShare(s(r["qr"]), "share-password", "值班员")
	check(t, err == nil && r["ok"] == true, r, err)
	next := target.cloud.(*Feishu).routeSnapshot()
	check(t, next.Active == "tbl_second" && len(next.Tables) == 2, "shard directory lost")
}
func TestConfigShareHTTPOriginAndNoStore(t *testing.T) {
	a, qr := shareFixture(t)
	for _, path := range []string{"/api/settings/share", "/api/settings/share/inspect", "/api/settings/share/import"} {
		for _, origin := range []string{"http://127.0.0.1:8721", "https://untrusted.example"} {
			body, _ := json.Marshal(M{"password": "share-password", "qr": qr, "staff": "值班员"})
			request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8721"+path, bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Origin", origin)
			response := httptest.NewRecorder()
			a.handler().ServeHTTP(response, request)
			if strings.Contains(origin, "untrusted") {
				check(t, response.Code == 403, "cross-origin share allowed")
			} else {
				check(t, response.Code == 200 && response.Header().Get("Cache-Control") == "no-store", response.Code, response.Header())
			}
		}
	}
}

func TestConfigShareOversizeAndIncompleteSource(t *testing.T) {
	a := unconfiguredShareTarget(t)
	result, err := a.createConfigShare("share-password")
	check(t, err == nil && result["ok"] == false, "incomplete source exported")
	source, _ := shareFixture(t)
	// An unusually large, poorly compressible secret must fail before QR rendering.
	var secret strings.Builder
	for i := 0; i < 300; i++ {
		secret.WriteString(uid())
	}
	source.cfg.Keytop.Password = secret.String()
	result, err = source.createConfigShare("share-password")
	check(t, err == nil && result["ok"] == false && strings.Contains(s(result["message"]), "备份"), "oversize QR not rejected", result, err)
}
