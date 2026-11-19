package app

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

// Config shares contain only connection settings, never staff, records or updater consent.
const configSharePrefix = "KTHSET1:"
const configShareMax = 1800 // Below a single QR's byte capacity at error correction M.
const configSharePlainMax = 16 << 10
const configShareLifetime = 10 * time.Minute

type configShare struct {
	Version int          `json:"v"`
	Expires int64        `json:"expires"`
	Keytop  KeytopConfig `json:"keytop"`
	Feishu  FeishuConfig `json:"feishu"`
	Tables  []string     `json:"tables,omitempty"`
	Active  string       `json:"active,omitempty"`
}

func shareCipher(password string, salt []byte) (cipher.AEAD, error) {
	if !backupPasswordValid(password) {
		return nil, fmt.Errorf("分享密码需为 8–256 个字符")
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
	return cipher.NewGCM(block)
}
func sealConfigShare(payload configShare, password string) (string, error) {
	plain, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	defer clear(plain)
	if len(plain) > configSharePlainMax {
		return "", fmt.Errorf("配置过大，请使用加密备份迁移")
	}
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err = zw.Write(plain); err != nil {
		return "", err
	}
	if err = zw.Close(); err != nil {
		return "", err
	}
	defer clear(compressed.Bytes())
	header := make([]byte, 28)
	if _, err = rand.Read(header); err != nil {
		return "", err
	}
	gcm, err := shareCipher(password, header[:16])
	if err != nil {
		return "", err
	}
	aad := append([]byte(configSharePrefix), header...)
	data := gcm.Seal(header, header[16:], compressed.Bytes(), aad)
	encoded := configSharePrefix + base64.RawURLEncoding.EncodeToString(data)
	if len(encoded) > configShareMax {
		return "", fmt.Errorf("配置超出单张二维码容量，请使用加密备份迁移")
	}
	return encoded, nil
}
func openConfigShare(encoded, password string) (configShare, error) {
	var payload configShare
	if len(encoded) > configShareMax || !strings.HasPrefix(encoded, configSharePrefix) {
		return payload, fmt.Errorf("请扫描本应用生成的配置二维码")
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(encoded, configSharePrefix))
	if err != nil || len(data) < 44 {
		return payload, fmt.Errorf("配置二维码内容无效")
	}
	gcm, err := shareCipher(password, data[:16])
	if err != nil {
		return payload, err
	}
	compressed, err := gcm.Open(nil, data[16:28], data[28:], append([]byte(configSharePrefix), data[:28]...))
	if err != nil {
		return payload, fmt.Errorf("分享密码错误或二维码已损坏")
	}
	defer clear(compressed)
	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return payload, fmt.Errorf("配置数据损坏")
	}
	defer zr.Close()
	plain, err := io.ReadAll(io.LimitReader(zr, configSharePlainMax+1))
	defer clear(plain)
	if err != nil || len(plain) > configSharePlainMax {
		return payload, fmt.Errorf("配置数据过大或已损坏")
	}
	decoder := json.NewDecoder(bytes.NewReader(plain))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&payload); err != nil || payload.Version != 1 {
		return payload, fmt.Errorf("配置二维码版本不受支持")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return payload, fmt.Errorf("配置数据格式无效")
	}
	now := time.Now().Unix()
	if payload.Expires <= now {
		return payload, fmt.Errorf("配置二维码已过期，请在电脑上重新生成")
	}
	if payload.Expires > now+int64(configShareLifetime/time.Second)+60 {
		return payload, fmt.Errorf("二维码有效期异常，请检查设备时间")
	}
	c := defaultConfig()
	c.Keytop = payload.Keytop
	c.Feishu = payload.Feishu
	if err = validateBackupConfig(c); err != nil {
		return payload, err
	}
	if !configured(c) || math.IsInf(n(c.Keytop.CouponID), 0) || math.Trunc(n(c.Keytop.CouponID)) != n(c.Keytop.CouponID) {
		return payload, fmt.Errorf("二维码中的停车平台配置不完整")
	}
	if err = validateBackupRouting(payload.routing(), c.Feishu); err != nil {
		return payload, err
	}
	return payload, nil
}
func (p configShare) routing() *feishuRouting {
	if len(p.Tables) == 0 && p.Active == "" {
		return nil
	}
	state := &feishuRouting{Active: p.Active}
	for _, id := range p.Tables {
		state.Tables = append(state.Tables, feishuTable{ID: id, Name: "台账分表", Written: true})
	}
	return state
}
func shareError(err error) (M, error) {
	return M{"ok": false, "code": "CONFIG_SHARE_FAILED", "message": err.Error()}, nil
}
func (a *App) createConfigShare(password string) (M, error) {
	c, _, cloud := a.snapshot()
	if !configured(c) {
		return shareError(fmt.Errorf("请先保存完整的停车平台配置"))
	}
	payload := configShare{Version: 1, Expires: time.Now().Add(configShareLifetime).Unix(), Keytop: c.Keytop, Feishu: c.Feishu}
	if f, ok := cloud.(*Feishu); ok && f.Enabled() {
		state := f.routeSnapshot()
		if len(state.Tables) > 1 {
			for _, t := range state.Tables {
				payload.Tables = append(payload.Tables, t.ID)
			}
			payload.Active = state.Active
		}
	}
	// Validate before displaying a QR that could not be imported.
	checkConfig := defaultConfig()
	checkConfig.Keytop = c.Keytop
	checkConfig.Feishu = c.Feishu
	if err := validateBackupConfig(checkConfig); err != nil {
		return shareError(err)
	}
	encoded, err := sealConfigShare(payload, password)
	if err != nil {
		return shareError(err)
	}
	return ok(M{"qr": encoded, "expiresAt": payload.Expires}), nil
}
func (a *App) inspectConfigShare(encoded, password string) (M, error) {
	c, _, _ := a.snapshot()
	if configured(c) {
		return shareError(fmt.Errorf("本机已完成配置，扫码导入仅用于首次配置"))
	}
	p, err := openConfigShare(encoded, password)
	if err != nil {
		return shareError(err)
	}
	return ok(M{"username": p.Keytop.Username, "lotId": p.Keytop.LotID, "couponName": p.Keytop.CouponName, "feishuEnabled": p.Feishu.Enabled, "tableId": p.Feishu.TableID, "expiresAt": p.Expires}), nil
}
func (a *App) importConfigShare(encoded, password, staff string) (M, error) {
	staff = strings.TrimSpace(staff)
	if staff == "" || len([]rune(staff)) > 80 {
		return shareError(fmt.Errorf("请填写本机登记人（最多 80 个字符）"))
	}
	p, err := openConfigShare(encoded, password)
	if err != nil {
		return shareError(err)
	}
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	if len(a.active) > 0 {
		return shareError(fmt.Errorf("当前有登记正在处理，请稍后导入"))
	}
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	if configured(a.cfg) {
		return shareError(fmt.Errorf("本机已完成配置，扫码导入仅用于首次配置"))
	}
	next := a.cfg
	next.Keytop = p.Keytop
	next.Feishu = p.Feishu
	next.Staff = []string{staff}
	cloud := newFeishu(next.Feishu)
	cloud.attachStore(a.store)
	if cloud.initErr != nil {
		return shareError(cloud.initErr)
	}
	if state := p.routing(); state != nil {
		// Keep an existing local shard registry; only seed a new device's registry.
		b, e := json.Marshal(state)
		if e != nil {
			return nil, e
		}
		if _, e = a.store.db.Exec("INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO NOTHING", cloud.routeKey(), string(b)); e != nil {
			return nil, e
		}
		cloud.attachStore(a.store)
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
