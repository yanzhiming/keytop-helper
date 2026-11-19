package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func unusedPort(t *testing.T) int {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return port
}
func serviceFixture(t *testing.T) *Service {
	t.Helper()
	root := t.TempDir()
	c := defaultConfig()
	c.Port = unusedPort(t)
	c.Staff = []string{"tester"}
	c.Keytop.Username = "test"
	c.Keytop.Password = "test"
	c.Keytop.CouponID = 7
	c.Keytop.LotID = "test-lot"
	if e := writeJSON(filepath.Join(root, "config.json"), c); e != nil {
		t.Fatal(e)
	}
	if e := saveConfigSettings(root, c); e != nil {
		t.Fatal(e)
	}
	svc := newService(root, log.New(io.Discard, "", 0))
	if e := svc.Start(0); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(svc.Close)
	return svc
}
func TestServiceRestartPersistsPortAndLoadsWebSettings(t *testing.T) {
	svc := serviceFixture(t)
	old := svc.snapshot().Port
	c, e := loadConfig(svc.root)
	check(t, e == nil, e)
	c.UI.Title = "新标题"
	check(t, saveConfigSettings(svc.root, c) == nil, "save")
	port := unusedPort(t)
	check(t, svc.Restart(port) == nil, "restart")
	cfg, e := loadConfig(svc.root)
	check(t, e == nil && cfg.Port == port && cfg.UI.Title == "新标题" && cfg.Keytop.Password == "test", cfg.Port, e)
	r, e := http.Get(svc.snapshot().URL + "api/config")
	check(t, e == nil, e)
	defer r.Body.Close()
	var body M
	_ = json.NewDecoder(r.Body).Decode(&body)
	check(t, body["title"] == "新标题", body)
	_, e = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", old), 100*time.Millisecond)
	check(t, e != nil, "old port still open")
}
func TestInvalidOrOccupiedPortKeepsCurrentService(t *testing.T) {
	svc := serviceFixture(t)
	check(t, svc.Restart(0) != nil, "invalid port accepted")
	l, e := net.Listen("tcp", "127.0.0.1:0")
	check(t, e == nil, e)
	defer l.Close()
	check(t, svc.Restart(l.Addr().(*net.TCPAddr).Port) != nil, "occupied port accepted")
	r, e := http.Get(svc.snapshot().URL + "api/health")
	check(t, e == nil, e)
	r.Body.Close()
}
func TestRestartWaitsForIssuedRedemption(t *testing.T) {
	svc := serviceFixture(t)
	started, gate := make(chan struct{}), make(chan struct{})
	p := &fakeParking{found: true, coupon: M{"couponTime": 24, "onceMaxNum": 30, "totalNum": 100}, car: M{"parkingMinutes": 30}, use: func(context.Context, M) (M, error) { close(started); <-gate; return M{"code": 2000}, nil }}
	a := svc.app
	a.cfgMu.Lock()
	a.parking = p
	a.cloud = &fakeCloud{}
	a.cfgMu.Unlock()
	ready, e := a.preview(context.Background(), M{"plate": "浙A12345"})
	check(t, e == nil, e)
	body, _ := json.Marshal(M{"plate": "浙A12345", "staff": "tester", "previewToken": ready.preview["token"]})
	response := make(chan M, 1)
	go func() {
		res, e := http.Post(svc.snapshot().URL+"api/redeem", "application/json", bytes.NewReader(body))
		if e != nil {
			response <- M{"error": e.Error()}
			return
		}
		defer res.Body.Close()
		var r M
		_ = json.NewDecoder(res.Body).Decode(&r)
		response <- r
	}()
	wait(t, started)
	done := make(chan struct{})
	go func() { defer close(done); _ = svc.Restart(svc.snapshot().Port) }()
	select {
	case <-done:
		close(gate)
		t.Fatal("restart interrupted redemption")
	case <-time.After(30 * time.Millisecond):
	}
	close(gate)
	wait(t, done)
	r := <-response
	check(t, r["ok"] == true && p.count() == 1, r)
	records, e := svc.app.store.all()
	check(t, e == nil && len(records) == 1 && records[0]["outcome"] == "SUCCESS", records, e)
}
func TestAutomaticPullUpdatesNonEmptyLedgerAndSortsByDate(t *testing.T) {
	a, p, cloud := fixture(t)
	old := sample(M{"time": "2010-01-01 00:00", "recordId": "old", "feishuState": "SYNCED"})
	mustSave(t, a, old, false)
	cloud.list = func(context.Context) ([]Record, error) {
		return []Record{sample(M{"recordId": "older", "time": "2011-01-01 00:00", "feishuState": "SYNCED"}), sample(M{"recordId": "latest", "time": day() + " 21:00", "feishuState": "SYNCED"})}, nil
	}
	a.startWorker()
	deadline := time.Now().Add(3 * time.Second)
	for a.pullState() == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	check(t, a.pullState() != nil, "startup did not refresh existing ledger")
	rows, e := a.store.all()
	check(t, e == nil && len(rows) == 3 && rows[0]["recordId"] == "latest" && rows[2]["recordId"] == "old", rows, e)
	check(t, p.count() == 0, "read caused redemption")
}
func TestConcurrentPullSharesRequestAndProtectsPendingEdits(t *testing.T) {
	a, _, cloud := fixture(t)
	local := sample(M{"recordId": "same", "roomNo": "local correction"})
	mustSave(t, a, local, true)
	started, gate := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	cloud.list = func(context.Context) ([]Record, error) {
		calls.Add(1)
		close(started)
		<-gate
		return []Record{sample(M{"recordId": "same", "roomNo": "stale cloud", "feishuState": "SYNCED"})}, nil
	}
	first, second := make(chan int, 1), make(chan int, 1)
	go func() { n, _ := a.pull(context.Background()); first <- n }()
	wait(t, started)
	go func() { n, _ := a.pull(context.Background()); second <- n }()
	select {
	case <-second:
		close(gate)
		t.Fatal("pull returned too soon")
	case <-time.After(25 * time.Millisecond):
	}
	close(gate)
	check(t, <-first == 1 && <-second == 1 && calls.Load() == 1, calls.Load())
	check(t, get(t, a, s(local["localId"]))["roomNo"] == "local correction", "pending edit overwritten")
}
func TestFeishuFullPaginationKeepsOlderThanTwoMonths(t *testing.T) {
	cfg := defaultConfig().Feishu
	cfg.Enabled = true
	cfg.AppID = "id"
	cfg.AppSecret = "secret"
	cfg.AppToken = "app"
	cfg.TableID = "table"
	pages := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"token","expire":7200}`)
			return
		}
		pages++
		items := []M{}
		if pages == 1 {
			for i := 0; i < 500; i++ {
				items = append(items, M{"record_id": fmt.Sprint(i), "fields": M{cfg.FieldMap["date"]: "2010-01-01 00:00", cfg.FieldMap["plate"]: "浙A12345"}})
			}
		} else {
			check(t, r.URL.Query().Get("page_token") == "next", r.URL.RawQuery)
			items = append(items, M{"record_id": "latest", "fields": M{cfg.FieldMap["date"]: []any{M{"text": day() + " 21:00"}}}})
		}
		_ = json.NewEncoder(w).Encode(M{"code": 0, "data": M{"items": items, "has_more": pages == 1, "page_token": "next"}})
	}))
	defer server.Close()
	f := newFeishu(cfg)
	f.base = server.URL
	records, e := f.List(context.Background())
	check(t, e == nil && len(records) == 501 && pages == 2 && records[0]["time"] == "2010-01-01 00:00" && records[500]["time"] == day()+" 21:00", len(records), pages, e)
	a, _, _ := fixture(t)
	check(t, a.store.mergeRemote(records) == nil, "merge")
	body, status := api(t, a, "GET", "/api/records?scope=all&pageSize=5", nil)
	check(t, status == 200 && n(body["total"]) == 501 && n(body["pages"]) == 101, body["total"], body["pages"])
}
func TestWebSettingsPersistAllPublicConfiguration(t *testing.T) {
	a, _, _ := fixture(t)
	_ = writeJSON(filepath.Join(a.root, "config.json"), a.cfg)
	result, status := api(t, a, "POST", "/api/settings", M{"staff": []string{"tester"}, "title": "新标题", "keytop": M{"baseUrl": "https://example.test", "couponId": 123, "stcLotId": "lot-new", "couponName": "新券", "timeoutSec": 10, "inventoryWarnBelow": 2}, "feishu": M{"enabled": false, "fieldMap": M{"date": "日期"}}})
	check(t, status == 200 && result["ok"] == true, result)
	c, e := loadConfig(a.root)
	check(t, e == nil && c.UI.Title == "新标题" && n(c.Keytop.CouponID) == 123 && s(c.Keytop.LotID) == "lot-new" && c.Keytop.Password == "test" && c.Feishu.FieldMap["date"] == "日期", e)
	result, _ = api(t, a, "GET", "/api/settings", nil)
	check(t, obj(result["keytop"])["password"] == nil && obj(result["feishu"])["appSecret"] == nil, "secret exposed")
}

func TestFirstSetupRequiresAccountStaffLotAndCoupon(t *testing.T) {
	a, p, _ := fixture(t)
	a.cfgMu.Lock()
	a.cfg.Keytop.LotID = ""
	a.cfgMu.Unlock()
	result, _ := api(t, a, "GET", "/api/config", nil)
	check(t, result["configured"] == false, "missing lot must lock first setup")
	result = redeem(t, a, nil)
	check(t, result["code"] == "NOT_CONFIGURED" && p.count() == 0, result)
	a.cfgMu.Lock()
	a.cfg.Keytop.LotID = "test-lot"
	a.cfgMu.Unlock()
	result, _ = api(t, a, "GET", "/api/config", nil)
	check(t, result["configured"] == true, "complete settings must unlock")
}

func TestDetailCorrectionSupportsPlateAndNoPlateWithoutRedeeming(t *testing.T) {
	a, p, _ := fixture(t)
	r := sample(M{"outcome": "FAILED", "status": "失败", "plate": "WPCOLD", "mode": "noplate", "entryKey": "old-entry", "remark": "无牌车"})
	mustSave(t, a, r, false)
	input := M{"localId": r["localId"], "actor": "tester", "reason": "核对编码", "mode": "noplate", "code": "wpcnew"}
	result, e := a.edit(input, false)
	check(t, e == nil && result["ok"] == true, result, e)
	rec := get(t, a, s(r["localId"]))
	check(t, rec["plate"] == "WPCNEW" && rec["mode"] == "noplate" && rec["entryKey"] == "", rec)
	input = M{"localId": r["localId"], "actor": "tester", "reason": "更正识别方式", "mode": "plate", "plate": "浙A12345"}
	result, e = a.edit(input, false)
	check(t, e == nil && result["ok"] == true, result, e)
	rec = get(t, a, s(r["localId"]))
	check(t, !noPlateRecord(rec) && rec["mode"] == "plate" && len(inspectRecord(rec)) == 0, rec)
	input = M{"localId": r["localId"], "actor": "tester", "reason": "test", "mode": "noplate", "code": ""}
	result, e = a.edit(input, false)
	check(t, e == nil && result["code"] == "INVALID_CODE", result, e)
	entries, e := a.store.audit(s(r["localId"]))
	check(t, e == nil && len(entries) == 3 && p.count() == 0, entries, e)
}
