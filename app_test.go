package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeParking struct {
	mu          sync.Mutex
	calls       []M
	coupon, car M
	use         func(context.Context, M) (M, error)
	found       bool
}

func (f *fakeParking) Coupon(context.Context, any) (M, error) { return clone(f.coupon), nil }
func (f *fakeParking) Parking(context.Context, string, string, bool) (M, bool, string, error) {
	return clone(f.car), f.found, "车辆不在场", nil
}
func (f *fakeParking) Match(context.Context, string) ([]string, error) { return []string{}, nil }
func (f *fakeParking) LoggedIn() bool                                  { return true }
func (f *fakeParking) Use(ctx context.Context, in M) (M, error) {
	f.mu.Lock()
	f.calls = append(f.calls, clone(in))
	f.mu.Unlock()
	if f.use != nil {
		return f.use(ctx, in)
	}
	return M{"code": 2000, "data": M{}}, nil
}
func (f *fakeParking) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.calls) }

type fakeCloud struct {
	enabled bool
	add     func(context.Context, Record) (string, error)
	update  func(context.Context, string, Record) error
	list    func(context.Context) ([]Record, error)
}

func (f *fakeCloud) Enabled() bool { return f.enabled }
func (f *fakeCloud) Add(ctx context.Context, r Record) (string, error) {
	if f.add != nil {
		return f.add(ctx, r)
	}
	return "remote-" + s(r["localId"]), nil
}
func (f *fakeCloud) Update(ctx context.Context, id string, r Record) error {
	if f.update != nil {
		return f.update(ctx, id, r)
	}
	return nil
}
func (f *fakeCloud) List(ctx context.Context) ([]Record, error) {
	if f.list != nil {
		return f.list(ctx)
	}
	return []Record{}, nil
}
func (f *fakeCloud) Fields(context.Context) ([]string, error) { return []string{}, nil }
func fixture(t *testing.T) (*App, *fakeParking, *fakeCloud) {
	t.Helper()
	root := t.TempDir()
	c := defaultConfig()
	c.Staff = []string{"tester"}
	c.Keytop.Username = "test"
	c.Keytop.Password = "test"
	c.Keytop.CouponID = 7
	c.Keytop.LotID = "test-lot"
	st, e := openStore(filepath.Join(root, "data"), c)
	if e != nil {
		t.Fatal(e)
	}
	a := newApp(root, c, st, log.New(io.Discard, "", 0))
	p := &fakeParking{found: true, coupon: M{"couponId": 7, "couponName": "test", "couponTime": 24, "couponMoney": 10, "onceMaxNum": 30, "totalNum": 100}, car: M{"comeTime": time.Now().Add(-49 * time.Hour).UnixMilli()}}
	cloud := &fakeCloud{enabled: true}
	a.parking = p
	a.cloud = cloud
	t.Cleanup(func() { a.stopWorker(); a.store.close() })
	return a, p, cloud
}
func sample(patch M) Record {
	r := newRecord(M{"time": day() + " 12:00", "roomNo": "8302", "plate": "浙A12345", "staff": "tester", "couponName": "test", "money": "", "duration": "", "status": "成功", "remark": "", "feishuState": "PENDING", "outcome": "SUCCESS"})
	for k, v := range patch {
		r[k] = v
	}
	return r
}
func mustSave(t *testing.T, a *App, r Record, enqueue bool) {
	t.Helper()
	if e := a.store.save(r, enqueue); e != nil {
		t.Fatal(e)
	}
}
func get(t *testing.T, a *App, id string) Record {
	t.Helper()
	r, e := a.store.get(id)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func redeem(t *testing.T, a *App, patch M) M {
	t.Helper()
	in := M{"plate": "浙A12345", "staff": "tester"}
	for k, v := range patch {
		in[k] = v
	}
	r, e := a.redeem(in)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func api(t *testing.T, a *App, method, path string, in M) (M, int) {
	t.Helper()
	var b bytes.Buffer
	if in != nil {
		_ = json.NewEncoder(&b).Encode(in)
	}
	r := httptest.NewRequest(method, "http://127.0.0.1:8721"+path, &b)
	if in != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	out := M{}
	if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
		t.Fatalf("%s: %s", path, w.Body.String())
	}
	return out, w.Code
}
func check(t *testing.T, condition bool, args ...any) {
	t.Helper()
	if !condition {
		t.Fatal(args...)
	}
}
func wait(t *testing.T, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(3 * time.Second):
		t.Fatal("operation timed out")
	}
}

func TestPlateDefinitionsAndAnomalies(t *testing.T) {
	for _, plate := range []string{"浙A12345", "苏U906JZ", "浙AA12345", "京B1234警", "沪12345领", "123456使", "使123456", "粤Z1234港", "浙A1234学", "浙A1234挂", "浙A12345D"} {
		check(t, validPlate(plate), plate)
	}
	for _, plate := range []string{"ABC123", "A123456", "浙A12345678", "浙A12345已"} {
		check(t, !validPlate(plate), plate)
	}
	issues := inspectRecord(sample(M{"plate": "浙A12345 已"}))
	check(t, s(issues[0]["suggestion"]) == "浙A12345", issues)
}
func TestCalculationFallbacksAndLimits(t *testing.T) {
	tests := []struct {
		car              M
		unit, max, stock any
		amount           float64
		blocked          bool
	}{{M{"elapsedTime": "2天1小时"}, 24, 30, 100, 3, false}, {M{"parkingMinutes": 2881}, 24, 30, 100, 3, false}, {M{}, nil, nil, nil, 1, false}, {M{"parkingMinutes": 3000}, 24, 2, 100, 2, true}, {M{"parkingMinutes": 3000}, 24, 30, 1, 3, true}}
	for _, tt := range tests {
		p := calculate(tt.car, tt.unit, tt.max, tt.stock)
		check(t, n(p["amount"]) == tt.amount && p["blocked"] == tt.blocked, p)
	}
}
func TestTimeAndEntryIdentity(t *testing.T) {
	t.Setenv("TZ", "Asia/Shanghai")
	date, ok := parseTime("2026-11-13 20:26:00")
	check(t, ok, date)
	a, ok := parseTime(date.UnixMilli())
	check(t, ok && a.Equal(date), a)
	key := entryKey("浙A12345", false, "lot", M{"comeTime": time.Now().Add(-48 * time.Hour).UnixMilli()})
	r := sample(M{"time": "2020-01-01 01:00", "entryKey": key})
	check(t, duplicate([]Record{r}, "浙A12345", key, "成功") != nil, key)
	check(t, duplicate([]Record{r}, "浙A12345", "another", "成功") == nil, key)
}
func TestSameVehicleConcurrentAndDuplicate(t *testing.T) {
	a, p, _ := fixture(t)
	started, gate := make(chan struct{}), make(chan struct{})
	p.use = func(context.Context, M) (M, error) { close(started); <-gate; return M{"code": 2000}, nil }
	done := make(chan M, 1)
	go func() { r, _ := a.redeem(M{"plate": "浙A12345", "staff": "tester"}); done <- r }()
	wait(t, started)
	r := redeem(t, a, M{"confirmDuplicate": true})
	check(t, r["code"] == "IN_PROGRESS", r)
	rows, e := a.store.all()
	check(t, e == nil && s(rows[0]["outcome"]) == "PROCESSING", rows)
	close(gate)
	result := <-done
	check(t, result["ok"] == true, result)
	check(t, redeem(t, a, nil)["code"] == "DUPLICATE", r)
	check(t, p.count() == 1, p.count())
}
func TestMultipleCouponsAndDurableQueue(t *testing.T) {
	a, p, _ := fixture(t)
	r := redeem(t, a, nil)
	rec := obj(r["record"])
	check(t, r["ok"] == true && rec["duration"] == "72小时" && rec["money"] == "30", r)
	count, e := a.store.pendingCount()
	check(t, e == nil && count == 1, count)
	check(t, p.count() == 1, p.calls)
}
func TestUnknownTimeoutBlocksRedeductionAndManualVerification(t *testing.T) {
	a, p, _ := fixture(t)
	p.use = func(context.Context, M) (M, error) { return nil, errors.New("timeout") }
	r := redeem(t, a, nil)
	check(t, r["code"] == "VERIFICATION_REQUIRED", r)
	id := s(obj(r["record"])["localId"])
	check(t, get(t, a, id)["outcome"] == "UNKNOWN", r)
	check(t, redeem(t, a, M{"confirmDuplicate": true})["code"] == "VERIFICATION_REQUIRED", r)
	result, e := a.edit(M{"localId": id, "actor": "tester", "reason": "已核对停车平台", "outcome": "SUCCESS"}, true)
	check(t, e == nil && obj(result["record"])["outcome"] == "SUCCESS", result, e)
	check(t, p.count() == 1, p.count())
}
func TestExplicitUpstreamRejection(t *testing.T) {
	a, p, _ := fixture(t)
	p.use = func(context.Context, M) (M, error) { return M{"code": 4000, "message": "库存不足"}, nil }
	r := redeem(t, a, nil)
	check(t, r["code"] == "CONFIRM_FAILED" && obj(r["record"])["outcome"] == "FAILED", r)
}
func TestCrashRecoveryProcessingToUnknown(t *testing.T) {
	a, _, _ := fixture(t)
	r := sample(M{"outcome": "PROCESSING", "status": "处理中", "feishuState": "DISABLED"})
	mustSave(t, a, r, false)
	if e := a.store.close(); e != nil {
		t.Fatal(e)
	}
	st, e := openStore(filepath.Join(a.root, "data"), a.cfg)
	if e != nil {
		t.Fatal(e)
	}
	a.store = st
	recovered := get(t, a, s(r["localId"]))
	check(t, recovered["outcome"] == "UNKNOWN", recovered)
	audit, e := st.audit(s(r["localId"]))
	check(t, e == nil && len(audit) == 2, audit, e)
}
func TestResultAndPendingRollbackTogether(t *testing.T) {
	a, _, _ := fixture(t)
	r := sample(M{"outcome": "PROCESSING", "status": "处理中", "feishuState": "DISABLED"})
	mustSave(t, a, r, false)
	_, e := a.store.db.Exec("CREATE TRIGGER fail_queue BEFORE INSERT ON pending BEGIN SELECT RAISE(ABORT,'simulated queue write failure'); END;")
	if e != nil {
		t.Fatal(e)
	}
	next := clone(r)
	next["outcome"] = "SUCCESS"
	check(t, a.store.save(next, true) != nil, "must roll back")
	check(t, get(t, a, s(r["localId"]))["outcome"] == "PROCESSING", "intent must survive")
	count, _ := a.store.pendingCount()
	check(t, count == 0, count)
}

func TestConfirmedSuccessStorageFailureCannotBecomeFailedOrRededuct(t *testing.T) {
	a, p, _ := fixture(t)
	_, e := a.store.db.Exec("CREATE TRIGGER fail_queue BEFORE INSERT ON pending BEGIN SELECT RAISE(ABORT,'queue unavailable'); END;")
	check(t, e == nil, e)
	r := redeem(t, a, nil)
	check(t, r["code"] == "VERIFICATION_REQUIRED", r)
	rows, e := a.store.all()
	check(t, e == nil && len(rows) == 1 && rows[0]["outcome"] == "UNKNOWN" && rows[0]["upstreamOutcome"] == "SUCCESS", rows, e)
	check(t, redeem(t, a, nil)["code"] == "VERIFICATION_REQUIRED" && p.count() == 1, "must not redeem again")
}
func TestStalledCloudDoesNotBlockNextVehicle(t *testing.T) {
	a, p, cloud := fixture(t)
	old := sample(M{"plate": "浙C12345"})
	mustSave(t, a, old, true)
	started, gate, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	cloud.add = func(_ context.Context, r Record) (string, error) {
		close(started)
		<-gate
		return "remote-" + s(r["localId"]), nil
	}
	go func() { defer close(finished); _, _ = a.syncPending(context.Background(), false) }()
	wait(t, started)
	for _, plate := range []string{"浙A12345", "浙B12345"} {
		done := make(chan M, 1)
		go func() { r, _ := a.redeem(M{"plate": plate, "staff": "tester"}); done <- r }()
		select {
		case result := <-done:
			check(t, result["ok"] == true, result)
		case <-time.After(time.Second):
			close(gate)
			t.Fatal("cloud blocked intake")
		}
	}
	count, _ := a.store.pendingCount()
	check(t, count == 3 && p.count() == 2, count, p.count())
	close(gate)
	wait(t, finished)
	cloud.add = nil
	_, e := a.syncPending(context.Background(), false)
	check(t, e == nil, e)
	count, _ = a.store.pendingCount()
	check(t, count == 0 && p.count() == 2, count, p.count())
}
func TestAutomaticWorkerDrainsNewRows(t *testing.T) {
	a, p, cloud := fixture(t)
	first := sample(M{"plate": "浙C12345"})
	mustSave(t, a, first, true)
	started, gate, drained := make(chan struct{}), make(chan struct{}), make(chan struct{})
	cloud.add = func(ctx context.Context, r Record) (string, error) {
		if r["localId"] == first["localId"] {
			close(started)
			select {
			case <-gate:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		} else {
			close(drained)
		}
		return "remote-" + s(r["localId"]), nil
	}
	a.startWorker()
	wait(t, started)
	result := redeem(t, a, nil)
	check(t, result["ok"] == true, result)
	close(gate)
	wait(t, drained)
	a.stopWorker()
	check(t, p.count() == 1, p.count())
}
func TestAutomaticBackoffDoesNotRedeem(t *testing.T) {
	a, p, cloud := fixture(t)
	mustSave(t, a, sample(nil), true)
	calls := 0
	cloud.add = func(context.Context, Record) (string, error) { calls++; return "", errors.New("offline") }
	_, e := a.syncPending(context.Background(), false)
	check(t, e == nil, e)
	first, _ := a.store.pendingList()
	_, _ = a.syncPending(context.Background(), true)
	check(t, calls == 1, calls)
	_, _ = a.syncPending(context.Background(), false)
	second, _ := a.store.pendingList()
	check(t, calls == 2 && n(obj(second[0]["sync"])["nextRetryAt"]) > n(obj(first[0]["sync"])["nextRetryAt"]), first, second)
	check(t, p.count() == 0, p.count())
}

func TestConcurrentSyncRequestsShareOneBatch(t *testing.T) {
	a, _, cloud := fixture(t)
	mustSave(t, a, sample(nil), true)
	started, gate := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	cloud.add = func(context.Context, Record) (string, error) {
		calls.Add(1)
		close(started)
		<-gate
		return "remote", nil
	}
	first, second := make(chan M, 1), make(chan M, 1)
	go func() { r, _ := a.syncPending(context.Background(), false); first <- r }()
	wait(t, started)
	go func() { r, _ := a.syncPending(context.Background(), false); second <- r }()
	select {
	case <-second:
		close(gate)
		t.Fatal("sync returned before active batch")
	case <-time.After(25 * time.Millisecond):
	}
	close(gate)
	r1, r2 := <-first, <-second
	check(t, calls.Load() == 1 && n(r1["synced"]) == 1 && n(r2["synced"]) == 1, r1, r2, calls.Load())
}

func TestDisabledCloudAndRecoveredPendingRetainLocalSuccess(t *testing.T) {
	a, p, cloud := fixture(t)
	cloud.enabled = false
	r := sample(nil)
	mustSave(t, a, r, false)
	if e := a.store.close(); e != nil {
		t.Fatal(e)
	}
	st, e := openStore(filepath.Join(a.root, "data"), a.cfg)
	check(t, e == nil, e)
	a.store = st
	count, e := st.pendingCount()
	check(t, e == nil && count == 1, count, e)
	_, e = a.syncPending(context.Background(), false)
	check(t, e == nil, e)
	count, e = st.pendingCount()
	check(t, e == nil && count == 1 && get(t, a, s(r["localId"]))["status"] == "成功" && p.count() == 0, count, e)
}
func TestRemoteUpdateRetainsIDAndLocalCorrection(t *testing.T) {
	a, p, cloud := fixture(t)
	r := sample(M{"recordId": "same-remote", "roomNo": "corrected"})
	mustSave(t, a, r, true)
	check(t, a.store.mergeRemote([]Record{sample(M{"recordId": "same-remote", "roomNo": "stale", "feishuState": "SYNCED"})}) == nil, "merge")
	check(t, get(t, a, s(r["localId"]))["roomNo"] == "corrected", "overwritten")
	var updated string
	cloud.update = func(_ context.Context, id string, r Record) error { updated = id; return nil }
	_, e := a.syncPending(context.Background(), false)
	check(t, e == nil && updated == "same-remote", e, updated)
	check(t, get(t, a, s(r["localId"]))["feishuState"] == "SYNCED" && p.count() == 0, "sync failed")
}
func TestEditAuditAndPlateCorrection(t *testing.T) {
	a, p, _ := fixture(t)
	r := sample(M{"plate": "浙A12345 已"})
	mustSave(t, a, r, false)
	result, e := a.edit(M{"localId": r["localId"], "actor": "tester", "plate": "浙A12345", "reason": "去掉多余字符", "roomNo": "new"}, false)
	check(t, e == nil && result["ok"] == true, result, e)
	entries, e := a.store.audit(s(r["localId"]))
	check(t, e == nil && len(entries) == 2 && obj(entries[0]["before"])["plate"] == "浙A12345 已", entries, e)
	check(t, p.count() == 0, p.count())
}
func TestInvalidEditAndUnknownGuard(t *testing.T) {
	a, _, _ := fixture(t)
	r := sample(M{"outcome": "UNKNOWN"})
	mustSave(t, a, r, false)
	for _, in := range []M{{"localId": r["localId"], "actor": "nobody", "roomNo": "x"}, {"localId": r["localId"], "actor": "tester", "plate": "浙A12345", "reason": "x"}, {"localId": r["localId"], "actor": "tester", "plate": "ABC123", "reason": "x"}} {
		result, e := a.edit(in, false)
		check(t, e == nil && result["ok"] == false, result, e)
	}
}
func TestStalePreviewAndInventoryGuards(t *testing.T) {
	a, p, _ := fixture(t)
	preview, e := a.preview(context.Background(), M{"plate": "浙A12345"})
	check(t, e == nil, e)
	p.coupon["couponTime"] = 12
	check(t, redeem(t, a, M{"previewToken": preview.preview["token"]})["code"] == "PREVIEW_CHANGED", "stale")
	p.coupon["totalNum"] = 1
	check(t, redeem(t, a, nil)["code"] == "COUPON_LIMIT", "stock")
	p.coupon["totalNum"] = 100
	p.coupon["onceMaxNum"] = 2
	check(t, redeem(t, a, nil)["code"] == "COUPON_LIMIT", "max")
	check(t, p.count() == 0, "coupon dispatched")
}
func TestInvalidInputNotInLotAndNoPlate(t *testing.T) {
	a, p, _ := fixture(t)
	for _, patch := range []M{{"plate": "ABC123"}, {"staff": "other"}, {"mode": "noplate", "code": ""}} {
		check(t, redeem(t, a, patch)["ok"] == false, patch)
	}
	p.found = false
	check(t, redeem(t, a, nil)["code"] == "CAR_NOT_FOUND", "not found")
	p.found = true
	result := redeem(t, a, M{"mode": "noplate", "code": "wpc123"})
	check(t, result["ok"] == true && obj(result["record"])["plate"] == "WPC123", result)
}
func TestCSVMultilineRoundTripAndMigration(t *testing.T) {
	a, _, _ := fixture(t)
	r := sample(M{"remark": "第一行,逗号\r\n第二行\"引号\"\n第三行"})
	mustSave(t, a, r, false)
	export, e := a.store.exportCSV([]Record{r})
	check(t, e == nil, e)
	rows, e := parseLegacyCSV(export)
	check(t, e == nil && rows[1][8] == s(r["remark"]), rows, e)
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	_ = os.MkdirAll(dir, 0700)
	var b strings.Builder
	b.WriteString(csvLine(a.cfg.CSVHeader))
	row := []string{}
	for _, k := range recordFields[:11] {
		row = append(row, s(r[k]))
	}
	b.WriteString(csvLine(row))
	_ = os.WriteFile(filepath.Join(dir, "ledger.csv"), []byte(b.String()), 0600)
	pendingRecord := clone(r)
	delete(pendingRecord, "localId")
	queue, _ := json.Marshal([]Record{pendingRecord})
	_ = os.WriteFile(filepath.Join(dir, "feishu-pending.json"), queue, 0600)
	st, e := openStore(dir, a.cfg)
	check(t, e == nil, e)
	defer st.close()
	list, e := st.all()
	check(t, e == nil && len(list) == 1, list, e)
	pending, e := st.pendingList()
	check(t, e == nil && len(pending) == 1 && pending[0]["localId"] == list[0]["localId"], pending, e)
}
func TestBackupRestoresDataAndAudit(t *testing.T) {
	a, _, _ := fixture(t)
	r := sample(M{"couponAmount": 3})
	mustSave(t, a, r, true)
	_, e := a.store.update(s(r["localId"]), M{"roomNo": "changed"}, "tester", "test", true)
	check(t, e == nil, e)
	file, e := a.store.backup()
	check(t, e == nil, e)
	db, e := sql.Open("sqlite", file)
	check(t, e == nil, e)
	defer db.Close()
	restored, e := getRecord(db, s(r["localId"]))
	check(t, e == nil && restored["roomNo"] == "changed" && n(restored["couponAmount"]) == 3, restored, e)
	var count int
	e = db.QueryRow("SELECT COUNT(*) FROM audit").Scan(&count)
	check(t, e == nil && count == 2, count, e)
}
func TestFilterSummaryAndAnnotation(t *testing.T) {
	rows := annotate([]Record{sample(M{"couponAmount": 3}), sample(M{"outcome": "UNKNOWN", "status": "待核实", "staff": "other", "plate": "浙B12345"}), sample(M{"plate": "bad"})})
	filtered := filterRecords(rows, map[string]string{"q": "12345", "status": "success"}, "成功")
	check(t, len(filtered) == 1, filtered)
	report := summary(rows, "成功")
	check(t, n(report["success"]) == 2 && n(report["unknown"]) == 1 && n(report["coupons"]) == 3 && n(report["anomalies"]) == 1, report)
}
func TestHTTPInterfacesAndPreviewRequired(t *testing.T) {
	a, p, _ := fixture(t)
	for _, path := range []string{"/api/config", "/api/settings", "/api/status", "/api/health", "/api/records?scope=all", "/api/summary?scope=all", "/api/sync/status"} {
		r, status := api(t, a, "GET", path, nil)
		check(t, status == 200 && r["ok"] == true, path, r)
	}
	r, _ := api(t, a, "POST", "/api/redeem", M{"plate": "浙A12345", "staff": "tester"})
	check(t, r["code"] == "PREVIEW_CHANGED" && p.count() == 0, r)
	r, _ = api(t, a, "POST", "/api/redeem/preview", M{"plate": "浙A12345"})
	token := obj(r["preview"])["token"]
	r, _ = api(t, a, "POST", "/api/redeem", M{"plate": "浙A12345", "staff": "tester", "previewToken": token})
	check(t, r["ok"] == true && p.count() == 1, r)
}
func TestHTTPStaticOriginAndMalformedBodies(t *testing.T) {
	a, _, _ := fixture(t)
	for _, path := range []string{"/", "/registration"} {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8721"+path, nil)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, req)
		check(t, w.Code == 200 && strings.Contains(w.Body.String(), "<html"), w.Code)
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:8721/api/settings", strings.NewReader(`{broken`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	check(t, w.Code == 400, w.Code)
	r = httptest.NewRequest("GET", "http://127.0.0.1:8721/api/settings", nil)
	r.Header.Set("Origin", "https://evil.example")
	w = httptest.NewRecorder()
	a.handler().ServeHTTP(w, r)
	check(t, w.Code == 403, w.Code)
}
func TestSettingsKeepSecretsAndReload(t *testing.T) {
	a, _, _ := fixture(t)
	_ = writeJSON(filepath.Join(a.root, "config.json"), a.cfg)
	r, status := api(t, a, "POST", "/api/settings", M{"staff": []string{"new-staff"}, "username": "new-user", "password": "", "feishu": M{}})
	check(t, status == 200 && r["ok"] == true, r)
	loaded, e := loadConfig(a.root)
	check(t, e == nil && loaded.Keytop.Password == "test" && loaded.Keytop.Username == "new-user" && loaded.Staff[0] == "new-staff", e)
	r, _ = api(t, a, "GET", "/api/settings", nil)
	check(t, r["password"] == nil && r["hasPassword"] == true, r)
}
func TestPauseNeverDispatches(t *testing.T) {
	a, p, _ := fixture(t)
	a.paused.Store(true)
	check(t, redeem(t, a, nil)["code"] == "SERVICE_PAUSED" && p.count() == 0, "pause")
	a.paused.Store(false)
	check(t, redeem(t, a, nil)["ok"] == true, "resume")
}

func TestDisconnectAndGracefulShutdownPreserveIssuedRedemption(t *testing.T) {
	a, p, _ := fixture(t)
	started, gate := make(chan struct{}), make(chan struct{})
	p.use = func(context.Context, M) (M, error) { close(started); <-gate; return M{"code": 2000}, nil }
	preview, e := a.preview(context.Background(), M{"plate": "浙A12345"})
	check(t, e == nil, e)
	server := httptest.NewServer(a.handler())
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	body, _ := json.Marshal(M{"plate": "浙A12345", "staff": "tester", "previewToken": preview.preview["token"]})
	req, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/redeem", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		res, _ := http.DefaultClient.Do(req)
		if res != nil {
			res.Body.Close()
		}
	}()
	wait(t, started)
	cancel()
	wait(t, clientDone)
	stopped := make(chan struct{})
	go func() { defer close(stopped); _ = server.Config.Shutdown(context.Background()) }()
	select {
	case <-stopped:
		close(gate)
		t.Fatal("shutdown returned with an issued redemption still running")
	case <-time.After(25 * time.Millisecond):
	}
	close(gate)
	wait(t, stopped)
	rows, e := a.store.all()
	check(t, e == nil && len(rows) == 1 && rows[0]["outcome"] == "SUCCESS" && p.count() == 1, rows, e)
}
func TestDataDirectoryExclusiveLock(t *testing.T) {
	root := t.TempDir()
	release, e := lockRoot(root)
	check(t, e == nil, e)
	_, e = lockRoot(root)
	check(t, e != nil, "second instance acquired lock")
	release()
	release, e = lockRoot(root)
	check(t, e == nil, e)
	release()
}

func TestKeytopCookiesAndAuthRefresh(t *testing.T) {
	var logins, requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/login") {
			logins.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "login", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "other", Value: "kept", Path: "/"})
			fmt.Fprint(w, `{"code":2000,"data":{"mer":12,"stcId":34}}`)
			return
		}
		check(t, strings.Contains(r.Header.Get("Cookie"), "other=kept"), r.Header)
		requests.Add(1)
		if requests.Load() == 1 {
			fmt.Fprint(w, `{"code":3000}`)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: "updated", Path: "/"})
		fmt.Fprint(w, `{"code":2000,"data":[{"couponId":7}]}`)
	}))
	defer server.Close()
	k := newKeytop(KeytopConfig{BaseURL: server.URL, Username: "test", Password: "test", TimeoutSec: 1})
	_, e := k.Coupon(context.Background(), 7)
	check(t, e == nil && logins.Load() == 2 && k.cookies["SID"] == "updated" && k.cookies["other"] == "kept", e, k.cookies)
	_, e = k.Coupon(context.Background(), 999)
	var ae *apiError
	check(t, errors.As(e, &ae) && ae.Code == "COUPON_NOT_FOUND", e)
}
func TestFeishuUUIDIdempotencyAndRichDates(t *testing.T) {
	cfg := defaultConfig().Feishu
	cfg.Enabled = true
	cfg.AppID = "id"
	cfg.AppSecret = "secret"
	cfg.AppToken = "app"
	cfg.TableID = "table"
	r := sample(nil)
	var tokens []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.URL.Path, "tenant_access_token") {
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"token","expire":7200}`)
			return
		}
		tokens = append(tokens, req.URL.Query().Get("client_token"))
		fmt.Fprint(w, `{"code":0,"data":{"record":{"record_id":"remote"}}}`)
	}))
	defer server.Close()
	f := newFeishu(cfg)
	f.base = server.URL
	for i := 0; i < 2; i++ {
		id, e := f.Add(context.Background(), r)
		check(t, e == nil && id == "remote", id, e)
	}
	check(t, len(tokens) == 2 && tokens[0] == s(r["localId"]) && tokens[0] == tokens[1], tokens)
	fields := toFields(r, cfg.FieldMap)
	check(t, n(fields[cfg.FieldMap["date"]]) > 0, fields)
	row := fromFields(M{"record_id": "remote", "fields": M{cfg.FieldMap["date"]: fields[cfg.FieldMap["date"]], cfg.FieldMap["plate"]: []any{M{"text": "浙A"}, M{"text": "12345"}}}}, cfg.FieldMap)
	check(t, row["time"] == r["time"] && row["plate"] == "浙A12345", row)
}
