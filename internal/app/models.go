package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type M = map[string]any
type Record = M

type KeytopConfig struct {
	BaseURL            string `json:"baseUrl"`
	CouponID           any    `json:"couponId"`
	LotID              any    `json:"stcLotId"`
	CouponName         string `json:"couponName"`
	Amount             int    `json:"amount"`
	TimeoutSec         int    `json:"timeoutSec"`
	InventoryWarnBelow int    `json:"inventoryWarnBelow"`
	Username           string `json:"username,omitempty"`
	Password           string `json:"password,omitempty"`
}
type FeishuConfig struct {
	Enabled   bool              `json:"enabled"`
	AppID     string            `json:"appId"`
	AppSecret string            `json:"appSecret"`
	AppToken  string            `json:"appToken"`
	TableID   string            `json:"tableId"`
	FieldMap  map[string]string `json:"fieldMap"`
}
type UpdateConfig struct {
	Automatic bool `json:"automatic"`
}

type Config struct {
	Updates UpdateConfig      `json:"updates"`
	Port    int               `json:"port"`
	Keytop  KeytopConfig      `json:"keytop"`
	Feishu  FeishuConfig      `json:"feishu"`
	Staff   []string          `json:"staff"`
	Labels  map[string]string `json:"labels"`
	UI      struct {
		Title string `json:"title"`
	} `json:"ui"`
	CSVHeader []string `json:"csvHeader"`
}

func defaultConfig() Config {
	c := Config{Port: 8721, Staff: []string{"前台"}, Keytop: KeytopConfig{BaseURL: "https://kos.keytop.cn", CouponID: 0, LotID: "", CouponName: "停车抵扣券", Amount: 1, TimeoutSec: 20, InventoryWarnBelow: 10}, Labels: map[string]string{"success": "成功", "fail": "失败", "remarkPrefix": "房间号", "hourUnit": "小时"}, CSVHeader: []string{"登记时间", "房间号", "车牌号", "登记人", "抵扣券", "抵扣金额", "抵扣时长", "状态", "备注", "飞书状态", "记录ID"}}
	c.UI.Title = "科拓酒店停车台账助手"
	c.Feishu.FieldMap = map[string]string{"roomNo": "房间号", "plate": "车牌号", "date": "登记日期", "staff": "登记人", "coupon": "抵扣券", "money": "抵扣金额", "duration": "抵扣时长", "status": "状态", "remark": "备注"}
	return c
}

func configured(c Config) bool {
	return strings.TrimSpace(c.Keytop.Username) != "" && c.Keytop.Password != "" && len(c.Staff) > 0 && n(c.Keytop.CouponID) > 0 && strings.TrimSpace(s(c.Keytop.LotID)) != ""
}

func loadConfig(root string) (Config, error) {
	c := defaultConfig()
	if b, e := os.ReadFile(filepath.Join(root, "config.json")); e == nil {
		if e = json.Unmarshal(b, &c); e != nil {
			return c, fmt.Errorf("config.json: %w", e)
		}
	} else if !os.IsNotExist(e) {
		return c, e
	} else if e = writeJSON(filepath.Join(root, "config.json"), c); e != nil {
		return c, e
	}
	// config.json remains a compatible base; settings.json atomically stores all web overrides.
	baseStaff := c.Staff
	c.Keytop.Username = ""
	c.Keytop.Password = ""
	c.Feishu.Enabled = false
	if b, e := os.ReadFile(filepath.Join(root, "settings.json")); e == nil {
		if e = json.Unmarshal(b, &c); e != nil {
			return c, fmt.Errorf("settings.json: %w", e)
		}
	} else if !os.IsNotExist(e) {
		return c, e
	}
	if len(c.Staff) == 0 {
		c.Staff = baseStaff
	}
	if c.Keytop.TimeoutSec <= 0 {
		c.Keytop.TimeoutSec = 20
	}
	if c.Port <= 0 {
		c.Port = 8721
	}
	return c, nil
}
func saveConfigSettings(root string, c Config) error {
	return writeJSON(filepath.Join(root, "settings.json"), c)
}
func writeJSON(file string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return atomicWrite(file, append(b, '\n'))
}
func atomicWrite(file string, b []byte) error {
	if e := os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(file), ".parking-*.tmp")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return replaceFile(tmp, file)
}
func uid() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
func s(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return string(x)
	}
	return fmt.Sprint(v)
}
func n(v any) float64 { f, _ := strconv.ParseFloat(s(v), 64); return f }
func obj(v any) M {
	if x, ok := v.(map[string]any); ok {
		return x
	}
	return M{}
}
func clone(m M) M {
	out := M{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
func first(v ...any) any {
	for _, x := range v {
		if s(x) != "" {
			return x
		}
	}
	return ""
}
func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
func cut(v any, limit int) string {
	r := []rune(strings.TrimSpace(s(v)))
	if len(r) > limit {
		r = r[:limit]
	}
	return string(r)
}
func iso() string        { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
func day() string        { return time.Now().Format("2006-01-02") }
func ok(v M) M           { v["ok"] = true; return v }
func fail(code string) M { return M{"ok": false, "code": code} }
func newRecord(fields M) Record {
	r := M{"localId": uid(), "time": "", "roomNo": "", "plate": "", "staff": "", "couponName": "", "money": "", "duration": "", "status": "", "remark": "", "feishuState": "", "recordId": ""}
	for k, v := range fields {
		r[k] = v
	}
	return r
}
