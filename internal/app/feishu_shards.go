package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

// Only an explicit capacity error can move an insertion to another table.
// Transport failures retain the original target and idempotency key.
type feishuError struct {
	Code       int
	Message    string
	RetryAfter time.Duration
}

func (e *feishuError) Error() string {
	message := e.Message
	switch e.Code {
	case 1254302:
		message = "飞书应用权限不足，请检查当前多维表格和数据表的管理、读写权限"
	case 1254100:
		message = "多维表格中的数据表或仪表盘数量已达上限，请清理无用表或更换多维表格"
	case 1254103:
		message = "数据表记录数量达到上限"
	case 99991401:
		message = "飞书应用的 IP 白名单阻止了访问，请检查白名单设置"
	case 99991403:
		message = "飞书本月 API 调用额度已用尽，请升级套餐或等待额度恢复"
	case 429, 1254290, 99991400:
		message = "飞书接口请求已限流，正在等待后重试"
	}
	return fmt.Sprintf("%s（飞书 %d）", message, e.Code)
}
func feishuCode(err error, codes ...int) bool {
	var api *feishuError
	if !errors.As(err, &api) {
		return false
	}
	for _, code := range codes {
		if api.Code == code {
			return true
		}
	}
	return false
}
func isFeishuThrottle(err error) bool {
	return feishuCode(err, 429, 1254290, 99991400)
}

type feishuTable struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Written bool   `json:"written,omitempty"`
}
type feishuRouting struct {
	Tables     []feishuTable `json:"tables"`
	Active     string        `json:"active"`
	Pending    string        `json:"pending,omitempty"`
	RetryAt    int64         `json:"retryAt,omitempty"`
	Error      string        `json:"error,omitempty"`
	ErrorCode  int           `json:"errorCode,omitempty"`
	LastSwitch string        `json:"lastSwitch,omitempty"`
	Message    string        `json:"message,omitempty"`
}

func (f *Feishu) routeKey() string {
	digest := sha256.Sum256([]byte(f.cfg.AppToken + "\x00" + f.cfg.TableID))
	return "feishu-shards:" + hex.EncodeToString(digest[:])
}
func (f *Feishu) attachStore(st *Store) {
	f.store = st
	var encoded string
	err := st.db.QueryRow("SELECT value FROM meta WHERE key=?", f.routeKey()).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err == nil {
		err = json.Unmarshal([]byte(encoded), &f.routing)
	}
	if err != nil {
		f.initErr = fmt.Errorf("无法读取分表配置，已保留本地队列：%w", err)
	}
}
func (f *Feishu) routeSnapshot() feishuRouting {
	f.routeMu.Lock()
	defer f.routeMu.Unlock()
	out := f.routing
	out.Tables = append([]feishuTable(nil), out.Tables...)
	if len(out.Tables) == 0 {
		out.Tables = []feishuTable{{ID: f.cfg.TableID, Name: "原始台账"}}
		out.Active = f.cfg.TableID
	}
	return out
}
func (f *Feishu) saveRoute(next feishuRouting) error {
	f.routeMu.Lock()
	defer f.routeMu.Unlock()
	if f.store != nil {
		data, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if _, err = f.store.db.Exec("INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", f.routeKey(), string(data)); err != nil {
			return err
		}
	}
	f.routing = next
	return nil
}
func (f *Feishu) SyncStatus() M {
	state := f.routeSnapshot()
	active := "原始台账"
	for _, table := range state.Tables {
		if table.ID == state.Active {
			active = table.Name
		}
	}
	message := state.Message
	if f.initErr != nil {
		state.Error = f.initErr.Error()
	}
	if state.Error != "" {
		message = state.Error
	}
	return M{"autoSplit": true, "tableCount": len(state.Tables), "activeTable": active, "message": message, "error": state.Error, "retryAt": state.RetryAt, "lastSwitch": state.LastSwitch, "blocked": state.RetryAt > time.Now().UnixMilli()}
}
func (f *Feishu) canAutoSync() bool {
	return f.initErr == nil && f.routeSnapshot().RetryAt <= time.Now().UnixMilli()
}
func (f *Feishu) holdSync(message string, delay time.Duration, codes ...int) {
	state := f.routeSnapshot()
	state.Error = message
	state.ErrorCode = 0
	if len(codes) > 0 {
		state.ErrorCode = codes[0]
	}
	state.RetryAt = time.Now().Add(delay).UnixMilli()
	// A failed write must never make an in-memory cooldown disappear.
	if err := f.saveRoute(state); err != nil {
		f.routeMu.Lock()
		f.routing = state
		f.routeMu.Unlock()
	}
}
func (f *Feishu) retrySync() error {
	if f.initErr != nil {
		return f.initErr
	}
	state := f.routeSnapshot()
	state.RetryAt = 0
	return f.saveRoute(state)
}
func (f *Feishu) pathFor(table string) string {
	return "/bitable/v1/apps/" + url.PathEscape(f.cfg.AppToken) + "/tables/" + url.PathEscape(table)
}
func (f *Feishu) bindRecord(r Record, table string) error {
	if f.store != nil {
		if err := f.store.transaction(func(tx *sql.Tx) error {
			current, err := getRecord(tx, s(r["localId"]))
			if err != nil {
				return err
			}
			if current == nil {
				return sql.ErrNoRows
			}
			current["feishuTableId"] = table
			current["feishuAppToken"] = f.cfg.AppToken
			current["feishuRootTableId"] = f.cfg.TableID
			return putRecord(tx, current)
		}); err != nil {
			return err
		}
	}
	r["feishuTableId"] = table
	r["feishuAppToken"] = f.cfg.AppToken
	r["feishuRootTableId"] = f.cfg.TableID
	return nil
}
func (f *Feishu) clientToken(r Record, table string) string {
	if table == f.cfg.TableID {
		return s(r["localId"])
	}
	digest := sha256.Sum256([]byte(s(r["localId"]) + "\x00" + f.cfg.AppToken + "\x00" + table))
	b := digest[:16]
	b[6] = (b[6] & 15) | 0x50
	b[8] = (b[8] & 63) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
func (f *Feishu) addRouted(ctx context.Context, r Record) (string, error) {
	f.writeMu.Lock()
	defer f.writeMu.Unlock()
	if f.initErr != nil {
		return "", f.initErr
	}
	if app := s(r["feishuAppToken"]); app != "" && app != f.cfg.AppToken {
		return "", fmt.Errorf("待补写记录已绑定原多维表格，请恢复原飞书配置后重试，避免跨表重复登记")
	}
	table := s(first(r["feishuTableId"], f.routeSnapshot().Active))
	for attempt := 0; attempt < 2; attempt++ {
		if err := f.bindRecord(r, table); err != nil {
			return "", err
		}
		data, err := f.request(ctx, "POST", f.pathFor(table)+"/records?client_token="+url.QueryEscape(f.clientToken(r, table)), M{"fields": toFields(r, f.cfg.FieldMap)})
		if err == nil {
			id := s(obj(data["record"])["record_id"])
			if id == "" {
				return "", fmt.Errorf("缺少远端记录编号；下次仍使用原分表和幂等键重试")
			}
			state := f.routeSnapshot()
			changed := false
			for i := range state.Tables {
				if state.Tables[i].ID == table && !state.Tables[i].Written {
					state.Tables[i].Written = true
					changed = true
				}
			}
			if changed || state.Error != "" || state.RetryAt != 0 {
				state.Error = ""
				state.ErrorCode = 0
				state.RetryAt = 0
				if e := f.saveRoute(state); e != nil {
					return "", e
				}
			}
			return id, nil
		}
		if !feishuCode(err, 1254103) {
			f.pauseForError(err)
			return "", err
		}
		if attempt == 1 {
			f.holdSync("新分表也已达到记录上限，请检查飞书容量或升级套餐；本地记录继续保留", 15*time.Minute)
			return "", err
		}
		table, err = f.nextTable(ctx, table)
		if err != nil {
			if isFeishuThrottle(err) || feishuCode(err, 99991401, 99991403) {
				f.pauseForError(err)
				return "", err
			}
			message := "台账已满，自动分表未完成：" + err.Error() + "。记录已保存在本地，可继续登记；修复权限或容量后重试补写"
			f.holdSync(message, 15*time.Minute)
			return "", fmt.Errorf("%s", message)
		}
	}
	return "", fmt.Errorf("分表切换未完成")
}

// Fetch complete pages; a partial table/field listing must not cause duplicate creation.
func (f *Feishu) pagedItems(ctx context.Context, path string) ([]M, error) {
	var out []M
	token := ""
	seen := map[string]bool{}
	for {
		target := path + "?page_size=100"
		if token != "" {
			target += "&page_token=" + url.QueryEscape(token)
		}
		data, err := f.request(ctx, "GET", target, nil)
		if err != nil {
			return nil, err
		}
		if items, ok := data["items"].([]any); ok {
			for _, item := range items {
				out = append(out, obj(item))
			}
		}
		if data["has_more"] != true {
			return out, nil
		}
		token = s(data["page_token"])
		if token == "" || seen[token] {
			return nil, fmt.Errorf("飞书分页令牌无效")
		}
		seen[token] = true
	}
}
func (f *Feishu) shardFields(ctx context.Context) ([]M, error) {
	fields, err := f.pagedItems(ctx, f.tablePath()+"/fields")
	if err != nil {
		return nil, err
	}
	byName := map[string]M{}
	for _, field := range fields {
		byName[s(field["field_name"])] = field
	}
	out := []M{}
	seen := map[string]bool{}
	// A text plate column is a valid primary field, unlike single-select staff/status columns.
	for _, key := range []string{"plate", "date", "roomNo", "staff", "coupon", "money", "duration", "status", "remark"} {
		name := f.cfg.FieldMap[key]
		if name == "" || seen[name] {
			return nil, fmt.Errorf("字段对应缺失或重复：%s", key)
		}
		seen[name] = true
		field := byName[name]
		if field == nil {
			return nil, fmt.Errorf("原台账缺少字段：%s", name)
		}
		typ := int(n(field["type"]))
		if !contains([]string{"1", "2", "3", "5", "13"}, fmt.Sprint(typ)) {
			return nil, fmt.Errorf("字段 %s 的类型暂不支持自动分表，请改用文本、数字、日期或单选字段", name)
		}
		if key == "plate" && typ != 1 {
			return nil, fmt.Errorf("自动分表要求车牌字段为文本类型")
		}
		next := M{"field_name": name, "type": typ}
		property := obj(field["property"])
		copied := M{}
		for _, key := range []string{"date_formatter", "formatter"} {
			if value, ok := property[key]; ok {
				copied[key] = value
			}
		}
		if options, ok := property["options"].([]any); ok {
			choices := []M{}
			for _, option := range options {
				o := obj(option)
				choices = append(choices, M{"name": o["name"], "color": o["color"]})
			}
			copied["options"] = choices
		}
		if len(copied) > 0 {
			next["property"] = copied
		}
		out = append(out, next)
	}
	return out, nil
}
func (f *Feishu) nextTable(ctx context.Context, full string) (string, error) {
	if f.store == nil {
		return "", fmt.Errorf("分表需要本地持久化存储")
	}
	state := f.routeSnapshot()
	if state.Active != full {
		return state.Active, nil
	}
	if len(state.Tables) > 1 && !state.Tables[len(state.Tables)-1].Written {
		return "", fmt.Errorf("新分表仍无法新增记录，可能已达到多维表格或账号总容量；请在飞书检查套餐容量，系统不会继续创建空分表")
	}
	if state.Pending == "" {
		state.Pending = fmt.Sprintf("停车台账_%s_%03d", f.cfg.TableID, len(state.Tables)+1)
		if err := f.saveRoute(state); err != nil {
			return "", err
		}
	}
	tables, err := f.pagedItems(ctx, "/bitable/v1/apps/"+url.PathEscape(f.cfg.AppToken)+"/tables")
	if err != nil {
		return "", err
	}
	matches := []string{}
	for _, table := range tables {
		if s(table["name"]) == state.Pending {
			matches = append(matches, s(table["table_id"]))
		}
	}
	sort.Strings(matches)
	if len(matches) > 1 {
		return "", fmt.Errorf("检测到多个同名分表 %s，请在飞书中保留唯一名称后重试", state.Pending)
	}
	id := ""
	if len(matches) == 1 {
		id = matches[0]
	} else {
		fields, e := f.shardFields(ctx)
		if e != nil {
			return "", e
		}
		data, e := f.request(ctx, "POST", "/bitable/v1/apps/"+url.PathEscape(f.cfg.AppToken)+"/tables", M{"table": M{"name": state.Pending, "default_view_name": "停车台账", "fields": fields}})
		if e != nil {
			return "", e
		}
		id = s(data["table_id"])
	}
	if id == "" {
		return "", fmt.Errorf("缺少新分表编号，下次会先查找同名分表再重试")
	}
	state.Tables = append(state.Tables, feishuTable{ID: id, Name: state.Pending})
	state.Active = id
	state.Message = "原台账容量已满，已自动切换到 " + state.Pending
	state.LastSwitch = iso()
	state.Pending = ""
	state.Error = ""
	state.RetryAt = 0
	if err = f.saveRoute(state); err != nil {
		return "", err
	}
	return id, nil
}
func cloudSyncStatus(cloud Cloud) M {
	if f, ok := cloud.(*Feishu); ok {
		return f.SyncStatus()
	}
	return nil
}

func feishuResponseError(data M, response *http.Response) *feishuError {
	api := &feishuError{Code: int(n(data["code"])), Message: s(data["msg"])}
	if response != nil {
		seconds, _ := strconv.Atoi(response.Header.Get("x-ogw-ratelimit-reset"))
		if seconds > 0 && seconds <= 86400 {
			api.RetryAfter = time.Duration(seconds) * time.Second
		}
		if api.Code == 0 && response.StatusCode == 429 {
			api.Code = 429
		}
	}
	return api
}
func (f *Feishu) pauseForError(err error) {
	var api *feishuError
	if !errors.As(err, &api) {
		return
	}
	switch {
	case isFeishuThrottle(err):
		f.holdSync(err.Error(), max(time.Minute, api.RetryAfter), api.Code)
	case api.Code == 99991403:
		f.holdSync(err.Error(), 6*time.Hour, api.Code)
	case api.Code == 99991401:
		f.holdSync(err.Error(), 15*time.Minute, api.Code)
	}
}
func (f *Feishu) readsPaused() bool {
	state := f.routeSnapshot()
	return state.RetryAt > time.Now().UnixMilli() && (state.ErrorCode == 429 || state.ErrorCode == 1254290 || state.ErrorCode == 99991400 || state.ErrorCode == 99991401 || state.ErrorCode == 99991403)
}

func (f *Feishu) clearSyncError() error {
	state := f.routeSnapshot()
	if state.Error == "" && state.RetryAt == 0 {
		return nil
	}
	state.Error = ""
	state.ErrorCode = 0
	state.RetryAt = 0
	return f.saveRoute(state)
}
