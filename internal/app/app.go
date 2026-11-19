package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type App struct {
	webUpdates *webUpdateChecker
	store      *Store
	root       string
	logger     *log.Logger
	cfgMu      sync.RWMutex
	cfg        Config
	parking    Parking
	cloud      Cloud
	activeMu   sync.Mutex
	active     map[string]bool
	syncMu     sync.Mutex
	flightMu   sync.Mutex
	flight     *syncJob
	syncing    atomic.Bool
	lastMu     sync.RWMutex
	lastSync   M
	lastPull   M
	pullMu     sync.Mutex
	pullFlight *pullJob
	pulling    atomic.Bool
	pullWake   chan struct{}
	wake       chan struct{}
	cancel     context.CancelFunc
	workers    sync.WaitGroup
	paused     atomic.Bool
	stopping   atomic.Bool
}

type syncJob struct {
	done   chan struct{}
	result M
	err    error
}
type pullJob struct {
	done  chan struct{}
	count int
	err   error
}

func newApp(root string, c Config, st *Store, logger *log.Logger) *App {
	cloud := newFeishu(c.Feishu)
	cloud.attachStore(st)
	return &App{webUpdates: runtimeWebUpdates(), root: root, cfg: c, store: st, logger: logger, parking: newKeytop(c.Keytop), cloud: cloud, active: map[string]bool{}, wake: make(chan struct{}, 1), pullWake: make(chan struct{}, 1)}
}
func (a *App) pullState() M {
	a.lastMu.RLock()
	defer a.lastMu.RUnlock()
	if a.lastPull == nil {
		return nil
	}
	return clone(a.lastPull)
}
func (a *App) schedulePull() {
	if a.stopping.Load() {
		return
	}
	select {
	case a.pullWake <- struct{}{}:
	default:
	}
}
func (a *App) snapshot() (Config, Parking, Cloud) {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	return a.cfg, a.parking, a.cloud
}
func (a *App) syncState() M {
	a.lastMu.RLock()
	defer a.lastMu.RUnlock()
	if a.lastSync == nil {
		return nil
	}
	return clone(a.lastSync)
}
func (a *App) schedule() {
	if a.stopping.Load() {
		return
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
}
func (a *App) startWorker() {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		retry := time.NewTicker(15 * time.Second)
		backup := time.NewTicker(time.Hour)
		defer retry.Stop()
		defer backup.Stop()
		lastBackupDay := ""
		a.schedule()
		for {
			select {
			case <-ctx.Done():
				return
			case <-a.wake:
			case <-retry.C:
			case <-backup.C:
				if day() == lastBackupDay {
					continue
				}
				if _, e := a.store.backup(); e != nil {
					a.logger.Printf("backup: %v", e)
				} else {
					lastBackupDay = day()
				}
				continue
			}
			if ctx.Err() != nil {
				return
			}
			if _, e := a.syncPending(ctx, true); e != nil {
				a.logger.Printf("background sync: %v", e)
			}
		}
	}()
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		timer := time.NewTicker(time.Minute)
		defer timer.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			_, _, cloud := a.snapshot()
			if cloud.Enabled() {
				if _, e := a.pull(ctx); e != nil && ctx.Err() == nil {
					a.logger.Printf("remote pull: %v", e)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			case <-a.pullWake:
			}
		}
	}()
}
func (a *App) stopWorker() {
	a.stopping.Store(true)
	if a.cancel != nil {
		a.cancel()
	}
	a.workers.Wait()
}
func (a *App) syncPending(ctx context.Context, automatic bool) (M, error) {
	a.flightMu.Lock()
	if job := a.flight; job != nil {
		a.flightMu.Unlock()
		select {
		case <-job.done:
			return clone(job.result), job.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	job := &syncJob{done: make(chan struct{})}
	a.flight = job
	a.flightMu.Unlock()
	result, e := a.runSync(ctx, automatic)
	a.flightMu.Lock()
	job.result = clone(result)
	job.err = e
	a.flight = nil
	close(job.done)
	a.flightMu.Unlock()
	if e == nil && ctx.Err() == nil && !a.stopping.Load() {
		_, _, cloud := a.snapshot()
		if f, ok := cloud.(*Feishu); ok && !f.canAutoSync() {
			return result, e
		}
		if cloud.Enabled() {
			list, err := a.store.pendingList()
			if err != nil {
				return result, err
			}
			for _, r := range list {
				if s(r["outcome"]) != "PROCESSING" && n(obj(r["sync"])["nextRetryAt"]) <= float64(time.Now().UnixMilli()) {
					a.schedule()
					break
				}
			}
		}
	}
	return result, e
}
func (a *App) runSync(ctx context.Context, automatic bool) (M, error) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	a.syncing.Store(true)
	defer a.syncing.Store(false)
	_, _, cloud := a.snapshot()
	synced, failed := 0, 0
	allowed := true
	if f, ok := cloud.(*Feishu); ok {
		if automatic {
			allowed = f.canAutoSync()
		} else if err := f.retrySync(); err != nil {
			return nil, err
		}
	}
	if cloud.Enabled() && allowed {
		list, e := a.store.pendingList()
		if e != nil {
			return nil, e
		}
		for _, snapshot := range list {
			if ctx.Err() != nil {
				break
			}
			if automatic && n(obj(snapshot["sync"])["nextRetryAt"]) > float64(time.Now().UnixMilli()) {
				continue
			}
			rec, e := a.store.get(s(snapshot["localId"]))
			if e != nil {
				return nil, e
			}
			if rec == nil || s(rec["outcome"]) == "PROCESSING" {
				continue
			}
			id := s(rec["localId"])
			if e = a.store.markSyncing(id); e != nil {
				return nil, e
			}
			remote := s(rec["recordId"])
			if remote != "" {
				e = cloud.Update(ctx, remote, rec)
			} else {
				remote, e = cloud.Add(ctx, rec)
			}
			if e == nil && remote != "" {
				if e = a.store.finishPending(id, remote); e != nil {
					return nil, e
				}
				synced++
			} else {
				message := "缺少远端记录编号"
				if e != nil {
					message = e.Error()
				}
				if e = a.store.failPending(id, message); e != nil {
					return nil, e
				}
				failed++
				if f, ok := cloud.(*Feishu); ok && !f.canAutoSync() {
					break
				}
			}
		}
	}
	left, e := a.store.pendingCount()
	if e != nil {
		return nil, e
	}
	result := M{"at": iso(), "synced": synced, "failed": failed, "left": left}
	a.lastMu.Lock()
	a.lastSync = clone(result)
	a.lastMu.Unlock()
	return result, nil
}
func inputVehicle(in M) (string, bool) {
	noPlate := s(in["mode"]) == "noplate"
	if noPlate {
		return strings.ToUpper(strings.TrimSpace(s(in["code"]))), true
	}
	return normalizePlate(in["plate"]), false
}

type Ready struct {
	response             M
	preview, coupon, car M
	lot                  string
}

func (a *App) preview(ctx context.Context, in M) (Ready, error) {
	c, parking, _ := a.snapshot()
	plate, noPlate := inputVehicle(in)
	if noPlate && (plate == "" || len([]rune(plate)) > 20) {
		return Ready{response: fail("INVALID_CODE")}, nil
	}
	if !noPlate && !validPlate(plate) {
		return Ready{response: fail("INVALID_PLATE")}, nil
	}
	if !configured(c) {
		return Ready{response: fail("NOT_CONFIGURED")}, nil
	}
	coupon, e := parking.Coupon(ctx, c.Keytop.CouponID)
	if e != nil {
		return Ready{}, e
	}
	lot := s(first(coupon["stcLotId"], c.Keytop.LotID))
	car, found, message, e := parking.Parking(ctx, plate, lot, noPlate)
	if e != nil {
		return Ready{}, e
	}
	if !found {
		res := fail("CAR_NOT_FOUND")
		res["detail"] = message
		return Ready{response: res}, nil
	}
	p := calculate(car, coupon["couponTime"], coupon["onceMaxNum"], coupon["totalNum"])
	key := entryKey(plate, noPlate, lot, car)
	records, e := a.store.all()
	if e != nil {
		return Ready{}, e
	}
	hit := duplicate(records, plate, key, c.Labels["success"])
	var dup any
	if hit != nil {
		r := obj(hit["record"])
		dup = M{"time": r["time"], "staff": r["staff"], "localId": r["localId"], "unresolved": hit["unresolved"], "processing": s(r["outcome"]) == "PROCESSING"}
	}
	mode := "plate"
	if noPlate {
		mode = "noplate"
	}
	basis := "本次入场"
	if key == "" {
		basis = "当日记录（未返回可靠入场时间）"
	}
	for k, v := range (M{"plate": plate, "mode": mode, "entryKey": key, "comeTime": first(car["comeTime"], ""), "elapsedTime": first(car["elapsedTime"], ""), "payable": s(car["payable"]), "couponName": first(coupon["couponName"], c.Keytop.CouponName), "lowStock": p["inventory"] != nil && n(p["inventory"]) <= float64(c.Keytop.InventoryWarnBelow), "duplicate": dup, "duplicateBasis": basis, "checkedAt": iso()}) {
		p[k] = v
	}
	p["token"] = hash([]any{plate, noPlate, key, p["amount"], p["hoursPerCoupon"], c.Keytop.CouponID, lot})
	return Ready{response: ok(M{"preview": p}), preview: p, coupon: coupon, car: car, lot: lot}, nil
}
func resultError(e error) M {
	code := "NETWORK"
	var ae *apiError
	if errors.As(e, &ae) {
		code = ae.Code
	}
	r := fail(code)
	r["detail"] = e.Error()
	return r
}
func (a *App) saveResult(rec Record, cloud Cloud) error {
	rec["feishuState"] = "DISABLED"
	if cloud.Enabled() {
		rec["feishuState"] = "PENDING"
	}
	if e := a.store.save(rec, cloud.Enabled()); e != nil {
		return e
	}
	a.schedule()
	return nil
}
func (a *App) redeem(in M) (M, error) {
	if a.paused.Load() || a.stopping.Load() {
		return fail("SERVICE_PAUSED"), nil
	}
	plate, noPlate := inputVehicle(in)
	prefix := "plate:"
	if noPlate {
		prefix = "code:"
	}
	key := prefix + plate
	a.activeMu.Lock()
	if a.active[key] {
		a.activeMu.Unlock()
		return fail("IN_PROGRESS"), nil
	}
	a.active[key] = true
	a.activeMu.Unlock()
	defer func() { a.activeMu.Lock(); delete(a.active, key); a.activeMu.Unlock() }()
	// Browser disconnects must not cancel an already issued coupon request.
	ctx := context.Background()
	c, parking, cloud := a.snapshot()
	staff := strings.TrimSpace(s(in["staff"]))
	if !contains(c.Staff, staff) {
		return fail("INVALID_STAFF"), nil
	}
	ready, e := a.preview(ctx, in)
	if e != nil {
		return resultError(e), nil
	}
	if ready.preview == nil {
		return ready.response, nil
	}
	p := ready.preview
	dup := obj(p["duplicate"])
	deny := func(code, detail string) M {
		r := fail(code)
		r["preview"] = p
		if detail != "" {
			r["detail"] = detail
		}
		return r
	}
	if dup["processing"] == true {
		return deny("IN_PROGRESS", ""), nil
	}
	if dup["unresolved"] == true {
		return deny("VERIFICATION_REQUIRED", "该车辆有结果待核实的抵扣，请先在台账中核实"), nil
	}
	if p["blocked"] == true {
		return deny("COUPON_LIMIT", strings.Join(p["warnings"].([]string), "；")), nil
	}
	if in["requirePreview"] == true && s(in["previewToken"]) == "" || s(in["previewToken"]) != "" && s(in["previewToken"]) != s(p["token"]) {
		return deny("PREVIEW_CHANGED", "停车时长、入场信息或券规则发生变化，请确认更新后的预览"), nil
	}
	if p["duplicate"] != nil && s(in["confirmDuplicate"]) != "true" {
		return deny("DUPLICATE", s(dup["time"])+" "+s(dup["staff"])), nil
	}
	room, note := cut(in["roomNo"], 20), cut(in["remark"], 200)
	parts := []string{}
	if noPlate {
		parts = append(parts, "无牌车")
	}
	if room != "" {
		parts = append(parts, c.Labels["remarkPrefix"]+" "+room)
	}
	if note != "" {
		parts = append(parts, note)
	}
	remark := strings.Join(parts, " ")
	rec := newRecord(M{"time": time.Now().Format("2006-01-02 15:04"), "roomNo": room, "plate": plate, "staff": staff, "couponName": p["couponName"], "remark": remark, "mode": p["mode"], "couponAmount": p["amount"], "entryKey": p["entryKey"], "entryTime": p["entryTime"], "hoursPerCoupon": p["hoursPerCoupon"], "outcome": "PROCESSING", "status": "处理中", "feishuState": "DISABLED"})
	if e = a.store.save(rec, false); e != nil {
		return nil, e
	}
	if !noPlate {
		if e = a.store.upsertPlate(M{"plate": plate, "comeTime": first(ready.car["comeTime"], ""), "elapsedTime": first(ready.car["elapsedTime"], ""), "at": rec["time"]}); e != nil {
			a.logger.Printf("recent plate cache: %v", e)
		}
	}
	result, e := parking.Use(ctx, M{"plate": plate, "couponId": c.Keytop.CouponID, "amount": p["amount"], "remark": remark, "stcLotId": ready.lot, "isNoPlate": noPlate})
	if e != nil {
		rec["outcome"] = "UNKNOWN"
		rec["status"] = "待核实"
		rec["verificationNote"] = "请求未取得明确结果：" + e.Error()
		if e = a.saveResult(rec, cloud); e != nil {
			return nil, e
		}
		r := fail("VERIFICATION_REQUIRED")
		r["detail"] = "抵扣请求已发出，但结果不明确。请核对停车平台记录，勿直接再次抵扣。"
		r["record"] = rec
		return r, nil
	}
	if n(result["code"]) != 2000 {
		rec["status"] = c.Labels["fail"]
		rec["outcome"] = "FAILED"
		rec["remark"] = remark + " " + s(first(result["message"], "抵扣未成功"))
		if e = a.saveResult(rec, cloud); e != nil {
			return nil, e
		}
		r := fail("CONFIRM_FAILED")
		r["detail"] = first(result["message"], result["code"])
		r["record"] = rec
		return r, nil
	}
	data := obj(result["data"])
	money := s(first(data["couponMoney"], data["actualMoney"], data["money"], data["payMoney"], data["discountMoney"]))
	duration := s(first(data["couponTime"], data["useTime"], data["duration"], data["freeTime"]))
	if duration != "" {
		duration += c.Labels["hourUnit"]
	}
	if money == "" && ready.coupon["couponMoney"] != nil {
		money = s(n(ready.coupon["couponMoney"]) * n(p["amount"]))
	}
	if duration == "" {
		duration = s(p["totalHours"]) + c.Labels["hourUnit"]
	}
	rec["money"] = money
	rec["duration"] = duration
	rec["status"] = c.Labels["success"]
	rec["outcome"] = "SUCCESS"
	if e = a.saveResult(rec, cloud); e != nil {
		a.logger.Printf("confirmed success persistence failed: %v", e)
		if e = a.saveResult(rec, cloud); e != nil {
			// Durable PROCESSING intent remains, recovered as UNKNOWN on restart. Never mark an upstream success FAILED.
			patch := M{"outcome": "UNKNOWN", "status": "待核实", "upstreamOutcome": "SUCCESS", "verificationNote": "停车平台已返回成功，本地抵扣结果或补写队列保存失败，请先核实"}
			if _, err := a.store.update(s(rec["localId"]), patch, "系统", "保存异常，转人工核实", false); err != nil {
				a.logger.Printf("persistence recovery failed: %v", err)
			}
			r := fail("VERIFICATION_REQUIRED")
			r["detail"] = "停车平台已返回成功，本地保存失败。请先核实，勿再次抵扣。"
			return r, nil
		}
	}
	coupon := clone(p)
	coupon["name"] = p["couponName"]
	coupon["money"] = money
	coupon["duration"] = duration
	return ok(M{"code": "OK", "record": rec, "coupon": coupon}), nil
}
func (a *App) edit(in M, verify bool) (M, error) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	c, _, cloud := a.snapshot()
	id := s(in["localId"])
	rec, e := a.store.get(id)
	if e != nil {
		return nil, e
	}
	if rec == nil && s(in["recordId"]) != "" {
		records, e := a.store.all()
		if e != nil {
			return nil, e
		}
		for _, r := range records {
			if s(r["recordId"]) == s(in["recordId"]) {
				if table := s(in["feishuTableId"]); table != "" && table != s(r["feishuTableId"]) {
					continue
				}
				if rec != nil {
					return fail("AMBIGUOUS_RECORD"), nil
				}
				rec = r
				id = s(r["localId"])
			}
		}
	}
	actor, reason := strings.TrimSpace(s(in["actor"])), strings.TrimSpace(s(in["reason"]))
	if !contains(c.Staff, actor) {
		return fail("INVALID_STAFF"), nil
	}
	if rec == nil {
		return fail("INVALID_RECORD"), nil
	}
	if s(rec["outcome"]) == "PROCESSING" {
		return fail("IN_PROGRESS"), nil
	}
	patch := M{}
	if verify {
		if s(rec["outcome"]) != "UNKNOWN" {
			return fail("INVALID_RECORD"), nil
		}
		outcome := s(in["outcome"])
		if reason == "" || !contains([]string{"SUCCESS", "FAILED"}, outcome) {
			return fail("REASON_REQUIRED"), nil
		}
		patch = M{"outcome": outcome, "status": c.Labels["fail"], "verificationNote": reason, "verifiedBy": actor, "verifiedAt": iso()}
		if outcome == "SUCCESS" {
			patch["status"] = c.Labels["success"]
			if s(rec["duration"]) == "" {
				patch["duration"] = s(n(rec["couponAmount"])*n(rec["hoursPerCoupon"])) + c.Labels["hourUnit"]
			}
		}
	} else {
		if v, ok := in["roomNo"]; ok {
			patch["roomNo"] = cut(v, 20)
		}
		_, hasPlate := in["plate"]
		_, hasCode := in["code"]
		_, hasMode := in["mode"]
		if hasPlate || hasCode || hasMode {
			mode := s(in["mode"])
			if mode == "" {
				mode = "plate"
			}
			if !contains([]string{"plate", "noplate"}, mode) {
				return fail("INVALID_MODE"), nil
			}
			plate, noPlate := inputVehicle(in)
			if noPlate {
				if plate == "" || len([]rune(plate)) > 20 {
					return fail("INVALID_CODE"), nil
				}
			} else if !validPlate(plate) {
				return fail("INVALID_PLATE"), nil
			}
			if reason == "" {
				return fail("REASON_REQUIRED"), nil
			}
			if s(rec["outcome"]) == "UNKNOWN" {
				return fail("VERIFICATION_REQUIRED"), nil
			}
			changed := plate != s(rec["plate"]) || noPlate != noPlateRecord(rec)
			if changed && !canEditVehicle(rec, c.Labels["success"]) {
				return fail("PLATE_LOCKED"), nil
			}
			patch["plate"] = plate
			patch["mode"] = mode
			if plate != s(rec["plate"]) || noPlate != noPlateRecord(rec) {
				patch["entryKey"] = ""
			}
		}
		if len(patch) == 0 {
			return fail("EMPTY_PATCH"), nil
		}
	}
	if cloud.Enabled() {
		patch["feishuState"] = "PENDING"
	}
	next, e := a.store.update(id, patch, actor, reason, cloud.Enabled())
	if e != nil {
		return nil, e
	}
	a.schedule()
	return ok(M{"record": next}), nil
}
func (a *App) pull(ctx context.Context) (int, error) {
	a.pullMu.Lock()
	if job := a.pullFlight; job != nil {
		a.pullMu.Unlock()
		select {
		case <-job.done:
			return job.count, job.err
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	job := &pullJob{done: make(chan struct{})}
	a.pullFlight = job
	a.pullMu.Unlock()
	a.pulling.Store(true)
	count, e := a.runPull(ctx)
	a.lastMu.Lock()
	state := clone(a.lastPull)
	state["attemptAt"] = iso()
	if e == nil {
		state["at"] = iso()
		state["count"] = count
		state["error"] = ""
	} else {
		state["error"] = e.Error()
	}
	a.lastPull = state
	a.lastMu.Unlock()
	a.pullMu.Lock()
	job.count = count
	job.err = e
	a.pulling.Store(false)
	a.pullFlight = nil
	close(job.done)
	a.pullMu.Unlock()
	return count, e
}
func (a *App) runPull(ctx context.Context) (int, error) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	_, _, cloud := a.snapshot()
	if e := ctx.Err(); e != nil {
		return 0, e
	}
	list, e := cloud.List(ctx)
	if e != nil {
		return 0, e
	}
	return len(list), a.store.mergeRemote(list)
}
func (a *App) backupResult() (M, error) {
	file, e := a.store.backup()
	return ok(M{"file": filepath.Base(file)}), e
}
func (a *App) activeCount() int { a.activeMu.Lock(); defer a.activeMu.Unlock(); return len(a.active) }
func (a *App) String() string   { return fmt.Sprintf("ParkingLedger Go (%s)", version) }
