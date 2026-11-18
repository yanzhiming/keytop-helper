package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type shardServer struct {
	mu              sync.Mutex
	created         int
	denyCreate      bool
	loseCreateReply bool
	loseRecordReply bool
	alwaysShardFull bool
	rateLimit       bool
	monthlyQuota    bool
	recordTokens    []string
	recordTables    []string
	updates         []string
	remote          map[string]string
	cfg             FeishuConfig
}

func (s *shardServer) handler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	reply := func(data M) { _ = json.NewEncoder(w).Encode(M{"code": 0, "data": data}) }
	fail := func(status, code int, message string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(M{"code": code, "msg": message})
	}
	if strings.Contains(r.URL.Path, "tenant_access_token") {
		_ = json.NewEncoder(w).Encode(M{"code": 0, "tenant_access_token": "test-token", "expire": 7200})
		return
	}
	root := "/bitable/v1/apps/app/tables"
	switch {
	case r.URL.Path == root && r.Method == "GET":
		items := []M{}
		if s.created > 0 {
			items = append(items, M{"table_id": "shard-2", "name": "停车台账_root_002"})
		}
		reply(M{"items": items, "has_more": false})
	case r.URL.Path == root && r.Method == "POST":
		if s.denyCreate {
			fail(403, 1254302, "RolePermNotAllow")
			return
		}
		var body M
		_ = json.NewDecoder(r.Body).Decode(&body)
		fields, _ := obj(body["table"])["fields"].([]any)
		if len(fields) != 9 {
			fail(400, 1254000, "missing fields")
			return
		}
		if s.created > 0 {
			fail(400, 1254000, "duplicate create")
			return
		}
		s.created++
		if s.loseCreateReply {
			s.loseCreateReply = false
			fail(503, 1255001, "response lost after create")
			return
		}
		reply(M{"table_id": "shard-2"})
	case strings.HasSuffix(r.URL.Path, "/fields"):
		fields := []M{}
		for key, name := range s.cfg.FieldMap {
			typ := 1
			if key == "money" {
				typ = 2
			}
			if key == "date" {
				typ = 5
			}
			fields = append(fields, M{"field_name": name, "type": typ})
		}
		reply(M{"items": fields, "has_more": false})
	case strings.HasSuffix(r.URL.Path, "/records") && r.Method == "POST":
		parts := strings.Split(r.URL.Path, "/")
		table := parts[len(parts)-2]
		token := r.URL.Query().Get("client_token")
		s.recordTokens = append(s.recordTokens, token)
		s.recordTables = append(s.recordTables, table)
		if s.monthlyQuota {
			fail(429, 99991403, "monthly quota exhausted")
			return
		}
		if s.rateLimit {
			fail(429, 1254290, "TooManyRequest")
			return
		}
		if table == "root" || s.alwaysShardFull {
			fail(400, 1254103, "RecordExceedLimit")
			return
		}
		if _, exists := s.remote[token]; !exists {
			s.remote[token] = fmt.Sprintf("remote-%d", len(s.remote)+1)
		}
		if s.loseRecordReply {
			s.loseRecordReply = false
			fail(503, 1255001, "response lost after insert")
			return
		}
		reply(M{"record": M{"record_id": s.remote[token]}})
	case strings.HasSuffix(r.URL.Path, "/records") && r.Method == "GET":
		reply(M{"items": []M{{"record_id": "same-id", "fields": toFields(sample(M{"plate": "京B12345"}), s.cfg.FieldMap)}}, "has_more": false})
	case r.Method == "PUT":
		s.updates = append(s.updates, r.URL.Path)
		reply(M{})
	default:
		fail(404, 1254000, "unexpected path")
	}
}
func shardFixture(t *testing.T) (*App, *shardServer, *Feishu) {
	t.Helper()
	a, _, _ := fixture(t)
	cfg := defaultConfig().Feishu
	cfg.Enabled = true
	cfg.AppID = "id"
	cfg.AppSecret = "secret"
	cfg.AppToken = "app"
	cfg.TableID = "root"
	mock := &shardServer{cfg: cfg, remote: map[string]string{}}
	server := httptest.NewServer(http.HandlerFunc(mock.handler))
	t.Cleanup(server.Close)
	f := newFeishu(cfg)
	f.base = server.URL
	f.attachStore(a.store)
	a.cloud = f
	return a, mock, f
}
func queued(t *testing.T, a *App) Record {
	t.Helper()
	r := sample(M{"feishuState": "PENDING", "outcome": "SUCCESS"})
	if e := a.store.save(r, true); e != nil {
		t.Fatal(e)
	}
	return r
}
func TestFeishuCapacitySplitsAndKeepsRecordRoutingAfterRestart(t *testing.T) {
	a, mock, f := shardFixture(t)
	r := queued(t, a)
	result, e := a.syncPending(context.Background(), false)
	check(t, e == nil && n(result["synced"]) == 1, result, e)
	saved, _ := a.store.get(s(r["localId"]))
	check(t, s(saved["feishuTableId"]) == "shard-2", saved)
	check(t, mock.created == 1 && len(mock.remote) == 1, mock.created, mock.remote)
	restarted := newFeishu(f.cfg)
	restarted.base = f.base
	restarted.attachStore(a.store)
	a.cloud = restarted
	next := queued(t, a)
	_, e = a.syncPending(context.Background(), false)
	check(t, e == nil, e)
	savedNext, _ := a.store.get(s(next["localId"]))
	check(t, s(savedNext["feishuTableId"]) == "shard-2" && mock.created == 1, savedNext)
	check(t, restarted.Update(context.Background(), s(saved["recordId"]), saved) == nil, "update shard")
	old := sample(M{"recordId": "old-id"})
	check(t, restarted.Update(context.Background(), "old-id", old) == nil, "update root")
	check(t, strings.Contains(mock.updates[0], "/shard-2/records/") && strings.Contains(mock.updates[1], "/root/records/"), mock.updates)
	records, e := restarted.List(context.Background())
	check(t, e == nil && len(records) == 2, records, e)
	check(t, a.store.mergeRemote(records) == nil, "merge shards")
	all, _ := a.store.all()
	count := 0
	for _, row := range all {
		if s(row["recordId"]) == "same-id" {
			count++
		}
	}
	check(t, count == 2, "same record IDs in different tables must stay separate", all)
}
func TestFeishuSplitFailurePausesBatchAndRetainsAllPending(t *testing.T) {
	a, mock, f := shardFixture(t)
	mock.denyCreate = true
	queued(t, a)
	queued(t, a)
	result, e := a.syncPending(context.Background(), false)
	check(t, e == nil && n(result["failed"]) == 1 && n(result["left"]) == 2, result, e)
	check(t, !f.canAutoSync() && s(f.SyncStatus()["error"]) != "", f.SyncStatus())
	before := len(mock.recordTokens)
	_, e = a.syncPending(context.Background(), true)
	check(t, e == nil && len(mock.recordTokens) == before, "cooldown must not hammer capacity errors")
	mock.denyCreate = false
	result, e = a.syncPending(context.Background(), false)
	check(t, e == nil && n(result["synced"]) == 2 && n(result["left"]) == 0, result, e)
}
func TestFeishuAmbiguousCreateFindsSameTableAfterRestart(t *testing.T) {
	a, mock, f := shardFixture(t)
	mock.loseCreateReply = true
	queued(t, a)
	_, e := a.syncPending(context.Background(), false)
	check(t, e == nil && mock.created == 1, e)
	restarted := newFeishu(f.cfg)
	restarted.base = f.base
	restarted.attachStore(a.store)
	a.cloud = restarted
	result, e := a.syncPending(context.Background(), false)
	check(t, e == nil && mock.created == 1 && n(result["synced"]) == 1, result, e)
}
func TestFeishuAmbiguousInsertionStaysOnBoundShardWithSameToken(t *testing.T) {
	a, mock, _ := shardFixture(t)
	mock.loseRecordReply = true
	r := queued(t, a)
	_, e := a.syncPending(context.Background(), false)
	check(t, e == nil, e)
	saved, _ := a.store.get(s(r["localId"]))
	check(t, s(saved["feishuTableId"]) == "shard-2", saved)
	result, e := a.syncPending(context.Background(), false)
	check(t, e == nil && n(result["synced"]) == 1, result, e)
	check(t, mock.created == 1 && len(mock.remote) == 1 && len(mock.recordTokens) == 3, mock.recordTokens)
	check(t, mock.recordTokens[1] == mock.recordTokens[2] && mock.recordTables[2] == "shard-2", mock.recordTokens, mock.recordTables)
}

func TestFeishuBaseCapacityCannotCreateEndlessEmptyShards(t *testing.T) {
	a, mock, _ := shardFixture(t)
	mock.alwaysShardFull = true
	queued(t, a)
	for i := 0; i < 3; i++ {
		result, e := a.syncPending(context.Background(), false)
		check(t, e == nil && n(result["left"]) == 1, result, e)
	}
	check(t, mock.created == 1, "must stop after the new empty table also refuses inserts", mock.created)
}

func TestCrossTableRecordIDsCannotChooseWrongRecordForEdit(t *testing.T) {
	a, _, _ := shardFixture(t)
	for _, table := range []string{"root", "shard-2"} {
		r := sample(M{"recordId": "shared-id", "feishuState": "SYNCED", "feishuTableId": table, "feishuAppToken": "app"})
		check(t, a.store.save(r, false) == nil, "save")
	}
	result, e := a.edit(M{"recordId": "shared-id", "actor": "tester", "roomNo": "1001", "reason": "test"}, false)
	check(t, e == nil && s(result["code"]) == "AMBIGUOUS_RECORD", result, e)
	result, e = a.edit(M{"recordId": "shared-id", "feishuTableId": "shard-2", "actor": "tester", "roomNo": "1001", "reason": "test"}, false)
	check(t, e == nil && result["ok"] == true && s(obj(result["record"])["feishuTableId"]) == "shard-2", result, e)
}

func TestFeishuRateLimitPausesSyncWithoutCreatingTables(t *testing.T) {
	a, mock, f := shardFixture(t)
	mock.rateLimit = true
	queued(t, a)
	result, e := a.syncPending(context.Background(), false)
	check(t, e == nil && n(result["left"]) == 1 && mock.created == 0, result, e)
	count := len(mock.recordTokens)
	restarted := newFeishu(f.cfg)
	restarted.base = f.base
	restarted.attachStore(a.store)
	a.cloud = restarted
	_, e = a.syncPending(context.Background(), true)
	check(t, e == nil && len(mock.recordTokens) == count, "persisted rate limit", e)
	check(t, restarted.SyncStatus()["blocked"] == true && mock.created == 0, restarted.SyncStatus())
}

func TestFeishuMonthlyQuotaStopsReadPollingAndKeepsLocalRecords(t *testing.T) {
	a, mock, f := shardFixture(t)
	mock.monthlyQuota = true
	r := queued(t, a)
	_, e := a.syncPending(context.Background(), false)
	check(t, e == nil, e)
	check(t, f.readsPaused() && s(f.SyncStatus()["error"]) != "", f.SyncStatus())
	before := len(mock.recordTokens)
	_, e = f.List(context.Background())
	check(t, e != nil && len(mock.recordTokens) == before, e)
	saved, _ := a.store.get(s(r["localId"]))
	check(t, s(saved["feishuState"]) == "PENDING", saved)
	check(t, f.retrySync() == nil, "manual retry")
	mock.monthlyQuota = false
	result, e := a.syncPending(context.Background(), false)
	check(t, e == nil && n(result["synced"]) == 1, result, e)
	check(t, s(f.SyncStatus()["error"]) == "", f.SyncStatus())
}
