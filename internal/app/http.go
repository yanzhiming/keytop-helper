package app

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func sendJSON(w http.ResponseWriter, r M, status int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(r)
}
func readInput(w http.ResponseWriter, r *http.Request) (M, error) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		return nil, fmt.Errorf("需要 application/json")
	}
	var input M
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if e := dec.Decode(&input); e != nil {
		return nil, e
	}
	if input == nil {
		return nil, fmt.Errorf("需要 JSON 对象")
	}
	var extra any
	if e := dec.Decode(&extra); e != io.EOF {
		return nil, fmt.Errorf("JSON 对象后包含多余内容")
	}
	return input, nil
}
func localRequest(r *http.Request) bool {
	host := r.Host
	if h, _, e := net.SplitHostPort(host); e == nil {
		host = h
	}
	if !contains([]string{"127.0.0.1", "localhost", "::1"}, host) {
		return false
	}
	origin := r.Header.Get("Origin")
	return origin == "" || origin == "http://"+r.Host
}
func (a *App) handler() http.Handler {
	web, _ := fs.Sub(assets, "dist")
	static := http.FileServer(http.FS(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				a.logger.Printf("handler panic: %v", e)
				sendJSON(w, fail("SERVER_ERROR"), 500)
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !localRequest(r) {
			sendJSON(w, fail("FORBIDDEN"), 403)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Method != "GET" && r.Method != "HEAD" {
				w.WriteHeader(405)
				return
			}
			if r.URL.Path == "/favicon.ico" {
				w.WriteHeader(204)
				return
			}
			if _, e := fs.Stat(web, strings.TrimPrefix(r.URL.Path, "/")); e != nil && !strings.Contains(filepath.Base(r.URL.Path), ".") {
				copy := r.Clone(r.Context())
				copy.URL.Path = "/"
				r = copy
			}
			if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
				w.Header().Set("Cache-Control", "no-cache")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			static.ServeHTTP(w, r)
			return
		}
		postPaths := []string{"/api/settings/share", "/api/settings/share/inspect", "/api/settings/share/import", "/api/settings/backup", "/api/settings/restore", "/api/feishu/test", "/api/redeem/preview", "/api/backup", "/api/redeem", "/api/record/room", "/api/record/edit", "/api/record/verify", "/api/feishu/pull", "/api/sync"}
		p := r.URL.Path
		isPost := contains(postPaths, p) || p == "/api/settings" && r.Method == "POST"
		if isPost && r.Method != "POST" || !isPost && r.Method != "GET" {
			sendJSON(w, fail("METHOD_NOT_ALLOWED"), 405)
			return
		}
		in := M{}
		if isPost {
			var e error
			in, e = readInput(w, r)
			if e != nil {
				sendJSON(w, M{"ok": false, "code": "INVALID_JSON", "detail": e.Error()}, 400)
				return
			}
		}
		result, e := a.route(r, in)
		if e != nil {
			a.logger.Printf("%s: %v", p, e)
			result = resultError(e)
			if result["code"] == "NETWORK" {
				result["code"] = "SERVER_ERROR"
			}
		}
		status := 200
		if result["code"] == "NOT_FOUND" {
			status = 404
		}
		if backup, ok := result["__settingsBackup"].([]byte); ok {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="keytop-settings-`+day()+`.plbackup"`)
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(backup)
			return
		}
		if csv, ok := result["__csv"].(string); ok {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="parking-ledger.csv"`)
			_, _ = w.Write([]byte(csv))
			return
		}
		sendJSON(w, result, status)
	})
}
func (a *App) filtered(r *http.Request) ([]Record, error) {
	params := map[string]string{}
	for k, values := range r.URL.Query() {
		if len(values) > 0 {
			params[k] = values[0]
		}
	}
	if params["scope"] != "all" && params["from"] == "" && params["to"] == "" {
		params["from"] = day()
		params["to"] = day()
	}
	records, e := a.store.all()
	if e != nil {
		return nil, e
	}
	c, _, _ := a.snapshot()
	return filterRecords(annotate(records), params, c.Labels["success"]), nil
}
func (a *App) route(r *http.Request, in M) (M, error) {
	c, parking, cloud := a.snapshot()
	p := r.URL.Path
	query := r.URL.Query()
	switch p {
	case "/api/updates/check":
		return a.webUpdates.check(r.Context(), query.Get("force") == "1"), nil
	case "/api/settings/share":
		return a.createConfigShare(s(in["password"]))
	case "/api/settings/share/inspect":
		return a.inspectConfigShare(s(in["qr"]), s(in["password"]))
	case "/api/settings/share/import":
		return a.importConfigShare(s(in["qr"]), s(in["password"]), s(in["staff"]))
	case "/api/settings/backup":
		return a.downloadSettingsBackup(s(in["password"]))
	case "/api/settings/restore":
		return a.restoreSettingsBackup(s(in["backup"]), s(in["password"]))
	case "/api/settings":
		if r.Method == "GET" {
			return ok(M{"staff": c.Staff, "title": c.UI.Title, "keytop": M{"baseUrl": c.Keytop.BaseURL, "couponId": c.Keytop.CouponID, "stcLotId": c.Keytop.LotID, "couponName": c.Keytop.CouponName, "timeoutSec": c.Keytop.TimeoutSec, "inventoryWarnBelow": c.Keytop.InventoryWarnBelow}, "username": c.Keytop.Username, "hasPassword": c.Keytop.Password != "", "configured": configured(c), "feishu": M{"enabled": cloud.Enabled(), "enabledFlag": c.Feishu.Enabled, "fieldMap": c.Feishu.FieldMap, "appId": c.Feishu.AppID, "hasSecret": c.Feishu.AppSecret != "", "appToken": c.Feishu.AppToken, "tableId": c.Feishu.TableID}}), nil
		}
		return a.changeSettings(in)
	case "/api/feishu/test":
		cfg := c.Feishu
		cfg.Enabled = true
		applyFeishu(&cfg, in)
		probe := newFeishu(cfg)
		if !probe.Enabled() {
			return fail("INCOMPLETE"), nil
		}
		fields, e := probe.Fields(r.Context())
		if e != nil {
			return M{"ok": false, "code": "FEISHU", "message": e.Error()}, nil
		}
		missing := []string{}
		for _, name := range cfg.FieldMap {
			if !contains(fields, name) {
				missing = append(missing, name)
			}
		}
		return ok(M{"fields": fields, "missing": missing}), nil
	case "/api/config":
		return ok(M{"title": c.UI.Title, "staff": c.Staff, "couponName": c.Keytop.CouponName, "amount": c.Keytop.Amount, "labels": c.Labels, "feishuEnabled": cloud.Enabled(), "configured": configured(c)}), nil
	case "/api/status":
		count, e := a.store.pendingCount()
		if e != nil {
			return nil, e
		}
		records, e := a.store.all()
		if e != nil {
			return nil, e
		}
		unresolved := 0
		for _, rec := range records {
			if s(rec["outcome"]) == "UNKNOWN" {
				unresolved++
			}
		}
		credentials := "MISSING"
		if configured(c) {
			credentials = "OK"
		}
		return ok(M{"credentials": credentials, "loggedIn": parking.LoggedIn(), "feishuEnabled": cloud.Enabled(), "pending": count, "syncing": a.syncing.Load(), "lastSync": a.syncState(), "lastPull": a.pullState(), "pulling": a.pulling.Load(), "storage": "SQLite", "unresolved": unresolved, "paused": a.paused.Load(), "backend": "go", "version": version, "feishuSync": cloudSyncStatus(cloud)}), nil
	case "/api/redeem/preview", "/api/parking/info":
		if p == "/api/parking/info" {
			mode := "plate"
			if query.Get("noplate") == "1" {
				mode = "noplate"
			}
			in = M{"plate": query.Get("plate"), "code": query.Get("plate"), "mode": mode}
		}
		ready, e := a.preview(r.Context(), in)
		if e != nil {
			return resultError(e), nil
		}
		if p == "/api/parking/info" && ready.preview != nil {
			result := clone(ready.preview)
			result["inLot"] = true
			return ok(result), nil
		}
		return ready.response, nil
	case "/api/redeem":
		in["requirePreview"] = true
		result, e := a.redeem(in)
		if e != nil {
			return nil, e
		}
		result["pending"], e = a.store.pendingCount()
		return result, e
	case "/api/suggest":
		prefix := strings.ToUpper(query.Get("plate"))
		prefix = strings.Map(func(c rune) rune {
			if c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 0x4e00 && c <= 0x9fa5 {
				return c
			}
			return -1
		}, prefix)
		items := []M{}
		if len([]rune(prefix)) < 3 {
			return ok(M{"items": items}), nil
		}
		seen := map[string]bool{}
		push := func(plate string, car M, source string) {
			if plate == "" || seen[plate] || len(items) >= 8 {
				return
			}
			seen[plate] = true
			items = append(items, M{"plate": plate, "comeTime": first(car["comeTime"], ""), "elapsedTime": first(car["elapsedTime"], ""), "source": source})
		}
		if matched, e := parking.Match(r.Context(), prefix); e == nil {
			for _, plate := range matched[:min(6, len(matched))] {
				car, _, _, _ := parking.Parking(r.Context(), plate, s(c.Keytop.LotID), false)
				push(plate, car, "match")
			}
		}
		list, e := a.store.matchPlates(prefix)
		if e != nil {
			return nil, e
		}
		for _, rec := range list {
			push(s(rec["plate"]), rec, "recent")
		}
		return ok(M{"items": items}), nil
	case "/api/records", "/api/records/export", "/api/summary":
		list, e := a.filtered(r)
		if e != nil {
			return nil, e
		}
		if p == "/api/summary" {
			return ok(M{"summary": summary(list, c.Labels["success"])}), nil
		}
		if p == "/api/records/export" {
			csv, e := a.store.exportCSV(list)
			return M{"__csv": csv}, e
		}
		size, _ := strconv.Atoi(query.Get("pageSize"))
		if size == 0 {
			size = 12
		}
		size = max(5, min(50, size))
		pages := max(1, (len(list)+size-1)/size)
		page, _ := strconv.Atoi(query.Get("page"))
		page = max(1, min(pages, page))
		count, e := a.store.pendingCount()
		if e != nil {
			return nil, e
		}
		all, e := a.store.all()
		if e != nil {
			return nil, e
		}
		staff := []string{}
		for _, rec := range all {
			name := s(rec["staff"])
			if name != "" && !contains(staff, name) {
				staff = append(staff, name)
			}
		}
		for _, rec := range list[min((page-1)*size, len(list)):min(page*size, len(list))] {
			rec["canEditPlate"] = canEditVehicle(rec, c.Labels["success"])
		}
		return ok(M{"page": page, "pages": pages, "total": len(list), "records": list[min((page-1)*size, len(list)):min(page*size, len(list))], "lastPull": a.pullState(), "pulling": a.pulling.Load(), "feishuEnabled": cloud.Enabled(), "pending": count, "summary": summary(list, c.Labels["success"]), "staff": staff}), nil
	case "/api/sync/status":
		records, e := a.store.all()
		if e != nil {
			return nil, e
		}
		pending, e := a.store.pendingList()
		if e != nil {
			return nil, e
		}
		syncStatus := cloudSyncStatus(cloud)
		rows := []M{}
		for _, rec := range pending {
			row := clone(obj(rec["sync"]))
			if n(syncStatus["retryAt"]) > n(row["nextRetryAt"]) {
				row["nextRetryAt"] = syncStatus["retryAt"]
			}
			for _, k := range []string{"localId", "plate", "time", "staff", "recordId"} {
				row[k] = rec[k]
			}
			rows = append(rows, row)
		}
		unresolved := []Record{}
		completed := 0
		for _, rec := range records {
			if s(rec["outcome"]) == "UNKNOWN" {
				unresolved = append(unresolved, rec)
			}
			if s(rec["feishuState"]) == "SYNCED" {
				completed++
			}
		}
		return ok(M{"enabled": cloud.Enabled(), "running": a.syncing.Load(), "lastSync": a.syncState(), "lastPull": a.pullState(), "pulling": a.pulling.Load(), "pending": rows, "completed": completed, "unresolved": unresolved, "feishuSync": cloudSyncStatus(cloud)}), nil
	case "/api/record/audit":
		list, e := a.store.audit(query.Get("localId"))
		return ok(M{"entries": list}), e
	case "/api/health":
		result, e := a.store.health()
		if e != nil {
			return nil, e
		}
		result["feishuConfigured"] = cloud.Enabled()
		result["keytopConfigured"] = configured(c)
		result["pending"], e = a.store.pendingCount()
		result["backend"] = "go"
		result["version"] = version
		return result, e
	case "/api/backup":
		return a.backupResult()
	case "/api/record/room", "/api/record/edit":
		return a.edit(in, false)
	case "/api/record/verify":
		return a.edit(in, true)
	case "/api/feishu/pull":
		if f, ok := cloud.(*Feishu); ok && f.readsPaused() {
			if err := f.retrySync(); err != nil {
				return nil, err
			}
		}
		if !cloud.Enabled() {
			return fail("FEISHU_DISABLED"), nil
		}
		count, e := a.pull(r.Context())
		if e != nil {
			return M{"ok": false, "code": "PULL_FAILED", "message": e.Error()}, nil
		}
		return ok(M{"count": count}), nil
	case "/api/sync":
		result, e := a.syncPending(r.Context(), false)
		if e != nil {
			return nil, e
		}
		return ok(M{"synced": result["synced"], "failed": result["failed"], "pending": result["left"], "feishuSync": cloudSyncStatus(cloud)}), nil
	}
	return fail("NOT_FOUND"), nil
}
func applyFeishu(c *FeishuConfig, in M) {
	if fm, ok := in["fieldMap"].(map[string]any); ok {
		next := map[string]string{}
		for k, v := range c.FieldMap {
			next[k] = v
		}
		for _, k := range []string{"roomNo", "plate", "date", "staff", "coupon", "money", "duration", "status", "remark"} {
			if v, exists := fm[k]; exists && strings.TrimSpace(s(v)) != "" {
				next[k] = strings.TrimSpace(s(v))
			}
		}
		c.FieldMap = next
	}
	for key, target := range map[string]*string{"appId": &c.AppID, "appSecret": &c.AppSecret, "appToken": &c.AppToken, "tableId": &c.TableID} {
		if v := strings.TrimSpace(s(in[key])); v != "" {
			*target = v
		}
	}
}
func (a *App) changeSettings(in M) (M, error) {
	staff := []string{}
	if values, ok := in["staff"].([]any); ok {
		for _, v := range values {
			if name := strings.TrimSpace(s(v)); name != "" {
				staff = append(staff, name)
			}
		}
	}
	if len(staff) == 0 {
		return fail("INVALID_STAFF"), nil
	}
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	if len(a.active) > 0 {
		return fail("IN_PROGRESS"), nil
	}
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	next := a.cfg
	next.Staff = staff
	if title, exists := in["title"]; exists {
		if strings.TrimSpace(s(title)) == "" {
			return M{"ok": false, "code": "INVALID_CONFIG", "message": "页面标题不能为空"}, nil
		}
		next.UI.Title = cut(title, 40)
	}
	if k, exists := in["keytop"].(map[string]any); exists {
		bad := func(message string) (M, error) {
			return M{"ok": false, "code": "INVALID_CONFIG", "message": message}, nil
		}
		if v, exists := k["baseUrl"]; exists {
			base := strings.TrimRight(strings.TrimSpace(s(v)), "/")
			u, e := url.Parse(base)
			if e != nil || u.Host == "" || !contains([]string{"http", "https"}, u.Scheme) || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
				return bad("请输入正确的平台接口地址")
			}
			next.Keytop.BaseURL = base
		}
		if v, exists := k["couponId"]; exists {
			number := n(v)
			if number <= 0 || math.Trunc(number) != number {
				return bad("抵扣券编号应为正整数")
			}
			next.Keytop.CouponID = number
		}
		if v, exists := k["stcLotId"]; exists {
			if strings.TrimSpace(s(v)) == "" {
				return bad("请填写停车场编号")
			}
			next.Keytop.LotID = strings.TrimSpace(s(v))
		}
		if v, exists := k["couponName"]; exists {
			if strings.TrimSpace(s(v)) == "" {
				return bad("请填写抵扣券名称")
			}
			next.Keytop.CouponName = cut(v, 80)
		}
		if v, exists := k["timeoutSec"]; exists {
			number := n(v)
			if number < 1 || number > 120 || math.Trunc(number) != number {
				return bad("请求超时应为 1–120 秒")
			}
			next.Keytop.TimeoutSec = int(number)
		}
		if v, exists := k["inventoryWarnBelow"]; exists {
			number := n(v)
			if number < 0 || math.Trunc(number) != number {
				return bad("低库存提醒应为非负整数")
			}
			next.Keytop.InventoryWarnBelow = int(number)
		}
	}
	if name := strings.TrimSpace(s(in["username"])); name != "" {
		next.Keytop.Username = name
	}
	if password := s(in["password"]); password != "" {
		next.Keytop.Password = password
	}
	if f, ok := in["feishu"].(map[string]any); ok {
		applyFeishu(&next.Feishu, f)
		next.Feishu.Enabled = next.Feishu.AppID != "" && next.Feishu.AppSecret != "" && next.Feishu.AppToken != "" && next.Feishu.TableID != ""
		if enabled, ok := f["enabled"].(bool); ok {
			next.Feishu.Enabled = enabled
		}
	}
	if e := saveConfigSettings(a.root, next); e != nil {
		return nil, e
	}
	a.cfg = next
	a.parking = newKeytop(next.Keytop)
	cloud := newFeishu(next.Feishu)
	cloud.attachStore(a.store)
	a.cloud = cloud
	a.schedule()
	a.schedulePull()
	return ok(M{"staff": staff, "configured": configured(next), "feishuEnabled": a.cloud.Enabled()}), nil
}

func newHTTPServer(address string, a *App) *http.Server {
	return &http.Server{Addr: address, Handler: a.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
}
