package app

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const settingsBackupHeader = "PLBKP\x01"
const settingsBackupMax = 512 << 10
const settingsBackupIterations = 600000

type settingsBackup struct {
	Format    string         `json:"format"`
	Schema    int            `json:"schema"`
	CreatedAt string         `json:"createdAt"`
	Config    Config         `json:"config"`
	Routing   *feishuRouting `json:"routing,omitempty"`
}

func backupPasswordValid(password string) bool {
	return len([]rune(password)) >= 8 && len([]rune(password)) <= 256 && strings.TrimSpace(password) != ""
}
func sealSettingsBackup(payload settingsBackup, password string) ([]byte, error) {
	if !backupPasswordValid(password) {
		return nil, fmt.Errorf("备份密码需为 8–256 个字符")
	}
	plain, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	if len(plain) > settingsBackupMax-64 {
		return nil, fmt.Errorf("设置数据超出备份大小限制")
	}
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	if _, err = rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, settingsBackupIterations, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	header := append([]byte(settingsBackupHeader), salt...)
	header = append(header, nonce...)
	return gcm.Seal(header, nonce, plain, header), nil
}
func openSettingsBackup(data []byte, password string) (settingsBackup, error) {
	var payload settingsBackup
	offset := len(settingsBackupHeader)
	if len(data) < offset+16+12+16 || len(data) > settingsBackupMax || !bytes.Equal(data[:offset], []byte(settingsBackupHeader)) {
		return payload, fmt.Errorf("文件不是受支持的加密设置备份")
	}
	if !backupPasswordValid(password) {
		return payload, fmt.Errorf("请输入至少 8 个字符的备份密码")
	}
	key, err := pbkdf2.Key(sha256.New, password, data[offset:offset+16], settingsBackupIterations, 32)
	if err != nil {
		return payload, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return payload, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return payload, err
	}
	headerEnd := offset + 16 + 12
	plain, err := gcm.Open(nil, data[offset+16:headerEnd], data[headerEnd:], data[:headerEnd])
	if err != nil {
		return payload, fmt.Errorf("备份密码错误或文件已损坏，当前设置未更改")
	}
	defer clear(plain)
	if err = json.Unmarshal(plain, &payload); err != nil || payload.Format != "keytop-settings" || payload.Schema != 1 {
		return payload, fmt.Errorf("备份格式或版本不受支持")
	}
	return payload, nil
}
func (a *App) downloadSettingsBackup(password string) (M, error) {
	config, _, cloud := a.snapshot()
	// Window port and ledger contents are outside the three web settings groups.
	config.Port = 0
	config.Updates = UpdateConfig{}
	config.Labels = nil
	config.CSVHeader = nil
	payload := settingsBackup{Format: "keytop-settings", Schema: 1, CreatedAt: iso(), Config: config}
	if f, ok := cloud.(*Feishu); ok && f.Enabled() {
		state := f.routeSnapshot()
		state.Error = ""
		state.ErrorCode = 0
		state.RetryAt = 0
		payload.Routing = &state
	}
	encrypted, err := sealSettingsBackup(payload, password)
	if err != nil {
		return M{"ok": false, "code": "BACKUP_FAILED", "message": err.Error()}, nil
	}
	return M{"__settingsBackup": encrypted}, nil
}
func validateBackupConfig(config Config) error {
	if strings.TrimSpace(config.UI.Title) == "" || len([]rune(config.UI.Title)) > 40 {
		return fmt.Errorf("备份中的页面标题无效")
	}
	if len(config.Staff) == 0 || len(config.Staff) > 100 {
		return fmt.Errorf("备份中的登记人列表无效")
	}
	seen := map[string]bool{}
	for _, staff := range config.Staff {
		if staff != strings.TrimSpace(staff) || staff == "" || len([]rune(staff)) > 80 || seen[staff] {
			return fmt.Errorf("备份中的登记人列表无效")
		}
		seen[staff] = true
	}
	parsed, err := url.Parse(config.Keytop.BaseURL)
	if err != nil || parsed.Host == "" || !contains([]string{"http", "https"}, parsed.Scheme) || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("备份中的停车平台地址无效")
	}
	if config.Keytop.TimeoutSec < 1 || config.Keytop.TimeoutSec > 120 || n(config.Keytop.CouponID) < 0 || config.Keytop.InventoryWarnBelow < 0 {
		return fmt.Errorf("备份中的停车平台参数无效")
	}
	seen = map[string]bool{}
	for _, key := range []string{"roomNo", "plate", "date", "staff", "coupon", "money", "duration", "status", "remark"} {
		name := config.Feishu.FieldMap[key]
		if strings.TrimSpace(name) == "" || len([]rune(name)) > 100 || seen[name] {
			return fmt.Errorf("备份中的飞书字段对应无效")
		}
		seen[name] = true
	}
	if config.Feishu.Enabled && (config.Feishu.AppID == "" || config.Feishu.AppSecret == "" || config.Feishu.AppToken == "" || config.Feishu.TableID == "") {
		return fmt.Errorf("备份中的飞书连接信息不完整")
	}
	return nil
}
func validateBackupRouting(state *feishuRouting, config FeishuConfig) error {
	if state == nil {
		return nil
	}
	if len(state.Tables) == 0 || len(state.Tables) > 1000 || state.Tables[0].ID != config.TableID {
		return fmt.Errorf("备份中的分表目录无效")
	}
	seen := map[string]bool{}
	active := false
	for _, table := range state.Tables {
		if table.ID == "" || len(table.ID) > 100 || strings.ContainsAny(table.ID, "/\\\x00") || seen[table.ID] {
			return fmt.Errorf("备份中的分表目录无效")
		}
		seen[table.ID] = true
		if table.ID == state.Active {
			active = true
		}
	}
	if !active {
		return fmt.Errorf("备份中的当前分表无效")
	}
	return nil
}
func (a *App) restoreSettingsBackup(encoded, password string) (M, error) {
	bad := func(message string) (M, error) {
		return M{"ok": false, "code": "RESTORE_FAILED", "message": message}, nil
	}
	if len(encoded) > settingsBackupMax*4/3+4 {
		return bad("备份文件过大")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return bad("备份文件编码无效")
	}
	payload, err := openSettingsBackup(data, password)
	if err != nil {
		return bad(err.Error())
	}
	if err = validateBackupConfig(payload.Config); err != nil {
		return bad(err.Error())
	}
	if err = validateBackupRouting(payload.Routing, payload.Config.Feishu); err != nil {
		return bad(err.Error())
	}
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	if len(a.active) > 0 {
		return bad("当前有登记正在处理，请稍后恢复设置")
	}
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	next := a.cfg
	next.UI = payload.Config.UI
	next.Staff = payload.Config.Staff
	next.Keytop = payload.Config.Keytop
	next.Feishu = payload.Config.Feishu
	cloud := newFeishu(next.Feishu)
	if payload.Routing != nil {
		// Never roll an existing local registry back to an older configuration backup.
		state := *payload.Routing
		state.Error = ""
		state.ErrorCode = 0
		state.RetryAt = 0
		b, e := json.Marshal(state)
		if e != nil {
			return nil, e
		}
		if _, e = a.store.db.Exec("INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO NOTHING", cloud.routeKey(), string(b)); e != nil {
			return nil, e
		}
	}
	cloud.attachStore(a.store)
	if cloud.initErr != nil {
		return bad(cloud.initErr.Error())
	}
	if err = saveConfigSettings(a.root, next); err != nil {
		return nil, err
	}
	a.cfg = next
	a.parking = newKeytop(next.Keytop)
	a.cloud = cloud
	a.schedule()
	a.schedulePull()
	return ok(M{"configured": configured(next)}), nil
}
