package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSettingsBackupEncryptedPortableRoundTrip(t *testing.T) {
	a, _, _ := fixture(t)
	a.cfg.Keytop.Password = "fixture-parking-password"
	a.cfg.Feishu.AppSecret = "fixture-feishu-secret"
	a.cfg.UI.Title = "备份测试"
	a.cfg.Staff = []string{"值班员"}
	result, e := a.downloadSettingsBackup("backup-password-123")
	check(t, e == nil, e)
	data, ok := result["__settingsBackup"].([]byte)
	check(t, ok, result)
	for _, secret := range []string{"fixture-parking-password", "fixture-feishu-secret", "值班员", "备份测试"} {
		check(t, !bytes.Contains(data, []byte(secret)), "plaintext leaked")
	}
	second, e := a.downloadSettingsBackup("backup-password-123")
	check(t, e == nil && !bytes.Equal(data, second["__settingsBackup"].([]byte)), "salt/nonce must be fresh")
	other, _, _ := fixture(t)
	other.cfg.Port = 9876
	record := sample(nil)
	mustSave(t, other, record, false)
	restored, e := other.restoreSettingsBackup(base64.StdEncoding.EncodeToString(data), "backup-password-123")
	check(t, e == nil && restored["ok"] == true, restored, e)
	config, err := loadConfig(other.root)
	check(t, err == nil, err)
	check(t, config.Keytop.Password == "fixture-parking-password" && config.Feishu.AppSecret == "fixture-feishu-secret" && config.UI.Title == "备份测试" && config.Staff[0] == "值班员", "settings differ")
	check(t, config.Port == 9876, "restore must preserve window port")
	saved, err := other.store.get(s(record["localId"]))
	check(t, err == nil && saved != nil, "ledger record lost")
}
func TestSettingsBackupRejectsWrongPasswordTamperAndPlaintext(t *testing.T) {
	a, _, _ := fixture(t)
	result, e := a.downloadSettingsBackup("correct-password")
	check(t, e == nil, e)
	data := result["__settingsBackup"].([]byte)
	modified := append([]byte(nil), data...)
	modified[len(modified)-1] ^= 1
	for _, test := range []struct {
		data     []byte
		password string
	}{{data, "wrong-password"}, {modified, "correct-password"}, {[]byte(`{"keytop":{"password":"plaintext"}}`), "correct-password"}, {[]byte{}, "correct-password"}} {
		before, _ := json.Marshal(a.cfg)
		result, e := a.restoreSettingsBackup(base64.StdEncoding.EncodeToString(test.data), test.password)
		after, _ := json.Marshal(a.cfg)
		check(t, e == nil && result["ok"] == false && bytes.Equal(before, after), result, e)
	}
	_, e = openSettingsBackup(make([]byte, settingsBackupMax+1), "correct-password")
	check(t, e != nil, "oversize accepted")
	result, e = a.downloadSettingsBackup("short")
	check(t, e == nil && result["ok"] == false, "weak password accepted")
}
func TestSettingsBackupRestoresShardsWithoutRollingBackNewerRegistry(t *testing.T) {
	a, _, f := shardFixture(t)
	a.cfg.Feishu = f.cfg
	state := f.routeSnapshot()
	state.Tables = append(state.Tables, feishuTable{ID: "shard-2", Name: "分表2", Written: true})
	state.Active = "shard-2"
	check(t, f.saveRoute(state) == nil, "route save")
	result, e := a.downloadSettingsBackup("correct-password")
	check(t, e == nil, e)
	data := result["__settingsBackup"].([]byte)
	other, _, _ := fixture(t)
	result, e = other.restoreSettingsBackup(base64.StdEncoding.EncodeToString(data), "correct-password")
	check(t, e == nil && result["ok"] == true, result, e)
	current := other.cloud.(*Feishu)
	check(t, current.routeSnapshot().Active == "shard-2", "registry not restored")
	next := current.routeSnapshot()
	next.Tables = append(next.Tables, feishuTable{ID: "shard-3", Name: "分表3", Written: true})
	next.Active = "shard-3"
	check(t, current.saveRoute(next) == nil, "newer route")
	result, e = other.restoreSettingsBackup(base64.StdEncoding.EncodeToString(data), "correct-password")
	check(t, e == nil && result["ok"] == true, result, e)
	check(t, other.cloud.(*Feishu).routeSnapshot().Active == "shard-3", "older backup rolled registry back")
}
func TestSettingsBackupInvalidConfigAndActiveRegistrationLeaveSettingsUnchanged(t *testing.T) {
	a, _, _ := fixture(t)
	payload := settingsBackup{Format: "keytop-settings", Schema: 1, Config: a.cfg}
	payload.Config.UI.Title = ""
	bad, e := sealSettingsBackup(payload, "correct-password")
	check(t, e == nil, e)
	result, e := a.restoreSettingsBackup(base64.StdEncoding.EncodeToString(bad), "correct-password")
	check(t, e == nil && result["ok"] == false, result, e)
	payload.Config = a.cfg
	good, e := sealSettingsBackup(payload, "correct-password")
	check(t, e == nil, e)
	a.active["fake-active-registration"] = true
	result, e = a.restoreSettingsBackup(base64.StdEncoding.EncodeToString(good), "correct-password")
	check(t, e == nil && result["ok"] == false && strings.Contains(s(result["message"]), "正在处理"), result, e)
}
func TestSettingsBackupHTTPDownloadAndOriginGuard(t *testing.T) {
	a, _, _ := fixture(t)
	for _, origin := range []string{"http://127.0.0.1:8721", "https://untrusted.example"} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8721/api/settings/backup", strings.NewReader(`{"password":"correct-password"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		res := httptest.NewRecorder()
		a.handler().ServeHTTP(res, req)
		if strings.Contains(origin, "untrusted") {
			check(t, res.Code == 403, "cross-origin backup allowed")
			continue
		}
		check(t, res.Code == 200 && res.Header().Get("Content-Type") == "application/octet-stream" && res.Header().Get("Cache-Control") == "no-store", res.Code, res.Header())
		check(t, strings.Contains(res.Header().Get("Content-Disposition"), ".plbackup") && bytes.HasPrefix(res.Body.Bytes(), []byte(settingsBackupHeader)), "bad download")
	}
}
