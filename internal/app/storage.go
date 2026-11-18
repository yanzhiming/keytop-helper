package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

var recordFields = []string{"time", "roomNo", "plate", "staff", "couponName", "money", "duration", "status", "remark", "feishuState", "recordId", "localId"}

type Store struct {
	db      *sql.DB
	dir     string
	header  []string
	plateMu sync.Mutex
}
type sqlOps interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func openStore(dir string, c Config) (*Store, error) {
	if e := os.MkdirAll(filepath.Join(dir, "logs"), 0700); e != nil {
		return nil, e
	}
	file := filepath.Join(dir, "ledger.sqlite")
	_, e := os.Stat(file)
	existing := e == nil
	// Back up an existing database with SQLite itself before recovery changes anything.
	db, e := sql.Open("sqlite", file)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	st := &Store{db: db, dir: dir, header: append(append([]string{}, c.CSVHeader...), "本地ID", "用券张数", "入场标识", "抵扣结果")}
	failed := true
	defer func() {
		if failed {
			db.Close()
		}
	}()
	if _, e = db.Exec(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;`); e != nil {
		return nil, e
	}
	if existing {
		if _, e = st.backup(); e != nil {
			return nil, fmt.Errorf("升级前备份失败: %w", e)
		}
	}
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY,value TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS records(local_id TEXT PRIMARY KEY,remote_id TEXT NOT NULL DEFAULT '',time TEXT NOT NULL,payload TEXT NOT NULL);
 CREATE INDEX IF NOT EXISTS record_time ON records(time); CREATE INDEX IF NOT EXISTS remote_ids ON records(remote_id);
 CREATE TABLE IF NOT EXISTS pending(local_id TEXT PRIMARY KEY,attempts INTEGER NOT NULL DEFAULT 0,last_error TEXT NOT NULL DEFAULT '',next_retry INTEGER NOT NULL DEFAULT 0,state TEXT NOT NULL DEFAULT 'PENDING',last_attempt TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS audit(id INTEGER PRIMARY KEY AUTOINCREMENT,local_id TEXT NOT NULL,at TEXT NOT NULL,actor TEXT NOT NULL,action TEXT NOT NULL,before_json TEXT NOT NULL,after_json TEXT NOT NULL,reason TEXT NOT NULL);`)
	if e != nil {
		return nil, e
	}
	if e = st.migrateCSV(); e != nil {
		return nil, e
	}
	e = st.transaction(func(tx *sql.Tx) error {
		records, e := allRecords(tx)
		if e != nil {
			return e
		}
		for _, r := range records {
			if s(r["outcome"]) == "PROCESSING" {
				before := clone(r)
				r["outcome"] = "UNKNOWN"
				r["status"] = "待核实"
				r["verificationNote"] = "服务重启，提交结果需要人工核实"
				if e = putRecord(tx, r); e != nil {
					return e
				}
				if e = addAudit(tx, s(r["localId"]), "系统", "恢复待核实", before, r, ""); e != nil {
					return e
				}
			}
			if s(r["feishuState"]) == "PENDING" {
				if e = addPending(tx, r); e != nil {
					return e
				}
			}
		}
		_, e = tx.Exec("UPDATE pending SET state='PENDING' WHERE state='SYNCING'")
		return e
	})
	if e != nil {
		return nil, e
	}
	failed = false
	return st, nil
}
func (st *Store) transaction(fn func(*sql.Tx) error) error {
	tx, e := st.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit()
}
func putRecord(q sqlOps, r Record) error {
	if s(r["localId"]) == "" {
		r["localId"] = uid()
	}
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	_, e = q.Exec(`INSERT INTO records(local_id,remote_id,time,payload) VALUES(?,?,?,?) ON CONFLICT(local_id) DO UPDATE SET remote_id=excluded.remote_id,time=excluded.time,payload=excluded.payload`, s(r["localId"]), s(r["recordId"]), s(r["time"]), string(b))
	return e
}
func getRecord(q sqlOps, id string) (Record, error) {
	var b string
	e := q.QueryRow("SELECT payload FROM records WHERE local_id=?", id).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	r := M{}
	e = json.Unmarshal([]byte(b), &r)
	return r, e
}
func allRecords(q sqlOps) ([]Record, error) {
	rows, e := q.Query("SELECT payload FROM records ORDER BY time DESC,rowid DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var b string
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		r := M{}
		if e = json.Unmarshal([]byte(b), &r); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func addAudit(q sqlOps, id, actor, action string, before, after Record, reason string) error {
	b, e := json.Marshal(before)
	if e != nil {
		return e
	}
	a, e := json.Marshal(after)
	if e != nil {
		return e
	}
	if actor == "" {
		actor = "系统"
	}
	_, e = q.Exec("INSERT INTO audit(local_id,at,actor,action,before_json,after_json,reason) VALUES(?,?,?,?,?,?,?)", id, iso(), actor, action, string(b), string(a), reason)
	return e
}
func addPending(q sqlOps, r Record) error {
	_, e := q.Exec("INSERT OR IGNORE INTO pending(local_id) VALUES(?)", s(r["localId"]))
	return e
}
func (st *Store) all() ([]Record, error)        { return allRecords(st.db) }
func (st *Store) get(id string) (Record, error) { return getRecord(st.db, id) }
func (st *Store) save(r Record, enqueue bool) error {
	return st.transaction(func(tx *sql.Tx) error {
		before, e := getRecord(tx, s(r["localId"]))
		if e != nil {
			return e
		}
		if e = putRecord(tx, r); e != nil {
			return e
		}
		if enqueue {
			if e = addPending(tx, r); e != nil {
				return e
			}
		}
		action := "登记"
		if before != nil {
			action = "抵扣结果"
		}
		return addAudit(tx, s(r["localId"]), s(r["staff"]), action, before, r, "")
	})
}
func (st *Store) update(id string, patch M, actor, reason string, enqueue bool) (Record, error) {
	var next Record
	e := st.transaction(func(tx *sql.Tx) error {
		rec, e := getRecord(tx, id)
		if e != nil {
			return e
		}
		if rec == nil {
			return sql.ErrNoRows
		}
		next = clone(rec)
		for k, v := range patch {
			next[k] = v
		}
		if e = putRecord(tx, next); e != nil {
			return e
		}
		if enqueue {
			if e = addPending(tx, next); e != nil {
				return e
			}
		}
		if actor != "" {
			return addAudit(tx, id, actor, "修改", rec, next, reason)
		}
		return nil
	})
	return next, e
}
func (st *Store) pendingCount() (int, error) {
	var n int
	e := st.db.QueryRow("SELECT COUNT(*) FROM pending").Scan(&n)
	return n, e
}
func (st *Store) pendingList() ([]Record, error) {
	rows, e := st.db.Query("SELECT r.payload,p.attempts,p.last_error,p.next_retry,p.state,p.last_attempt FROM pending p JOIN records r ON r.local_id=p.local_id ORDER BY r.time,p.local_id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var b, errText, state, at string
		var attempts int
		var retry int64
		if e = rows.Scan(&b, &attempts, &errText, &retry, &state, &at); e != nil {
			return nil, e
		}
		r := M{}
		if e = json.Unmarshal([]byte(b), &r); e != nil {
			return nil, e
		}
		r["sync"] = M{"attempts": attempts, "error": errText, "nextRetryAt": retry, "state": state, "lastAttempt": at}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (st *Store) markSyncing(id string) error {
	_, e := st.db.Exec("UPDATE pending SET state='SYNCING',last_attempt=? WHERE local_id=?", iso(), id)
	return e
}
func (st *Store) finishPending(id, remote string) error {
	return st.transaction(func(tx *sql.Tx) error {
		r, e := getRecord(tx, id)
		if e != nil {
			return e
		}
		if r == nil {
			return sql.ErrNoRows
		}
		r["feishuState"] = "SYNCED"
		r["recordId"] = remote
		if e = putRecord(tx, r); e != nil {
			return e
		}
		_, e = tx.Exec("DELETE FROM pending WHERE local_id=?", id)
		return e
	})
}
func (st *Store) failPending(id, message string) error {
	var attempts int
	e := st.db.QueryRow("SELECT attempts FROM pending WHERE local_id=?", id).Scan(&attempts)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	attempts++
	delay := 30 * time.Second * time.Duration(1<<min(attempts-1, 7))
	delay = min(delay, time.Hour)
	_, e = st.db.Exec("UPDATE pending SET attempts=?,last_error=?,next_retry=?,state='FAILED' WHERE local_id=?", attempts, cut(message, 500), time.Now().Add(delay).UnixMilli(), id)
	return e
}
func (st *Store) mergeRemote(remote []Record) error {
	return st.transaction(func(tx *sql.Tx) error {
		records, e := allRecords(tx)
		if e != nil {
			return e
		}
		byID := map[string]Record{}
		legacy := map[string]Record{}
		for _, r := range records {
			if s(r["recordId"]) != "" {
				byID[cloudRecordKey(r)] = r
				if s(r["feishuTableId"]) == "" {
					legacy[s(r["recordId"])] = r
				}
			}
		}
		for _, r := range remote {
			old := byID[cloudRecordKey(r)]
			if old == nil && (s(r["feishuTableId"]) == "" || s(r["feishuTableId"]) == s(r["feishuRootTableId"])) {
				old = legacy[s(r["recordId"])]
				delete(legacy, s(r["recordId"]))
			}
			if old != nil && s(old["feishuState"]) == "PENDING" {
				continue
			}
			next := clone(old)
			for k, v := range r {
				next[k] = v
			}
			if old != nil {
				next["localId"] = old["localId"]
			} else {
				next["localId"] = uid()
			}
			if e = putRecord(tx, next); e != nil {
				return e
			}
			byID[cloudRecordKey(next)] = next
		}
		return nil
	})
}
func (st *Store) audit(id string) ([]M, error) {
	rows, e := st.db.Query("SELECT id,at,actor,action,before_json,after_json,reason FROM audit WHERE local_id=? ORDER BY id DESC", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []M{}
	for rows.Next() {
		var num int64
		var at, actor, action, b, a, reason string
		if e = rows.Scan(&num, &at, &actor, &action, &b, &a, &reason); e != nil {
			return nil, e
		}
		var before, after any
		if e = json.Unmarshal([]byte(b), &before); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(a), &after); e != nil {
			return nil, e
		}
		out = append(out, M{"id": num, "at": at, "actor": actor, "action": action, "before": before, "after": after, "reason": reason})
	}
	return out, rows.Err()
}
func (st *Store) health() (M, error) {
	var check string
	var count int
	if e := st.db.QueryRow("PRAGMA quick_check").Scan(&check); e != nil {
		return nil, e
	}
	if e := st.db.QueryRow("SELECT COUNT(*) FROM records").Scan(&count); e != nil {
		return nil, e
	}
	return M{"ok": check == "ok", "storage": "SQLite", "records": count}, nil
}
func (st *Store) backup() (string, error) {
	dir := filepath.Join(st.dir, "backups")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	file := filepath.Join(dir, fmt.Sprintf("ledger.%d.sqlite", time.Now().UnixNano()))
	_, e := st.db.Exec("VACUUM INTO ?", file)
	return file, e
}
func (st *Store) close() error {
	_, e := st.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	ce := st.db.Close()
	if e != nil {
		return e
	}
	return ce
}
func csvLine(row []string) string {
	cells := make([]string, len(row))
	for i, v := range row {
		cells[i] = "\"" + strings.ReplaceAll(v, "\"", "\"\"") + "\""
	}
	return strings.Join(cells, ",") + "\r\n"
}
func (st *Store) exportCSV(records []Record) (string, error) {
	var b strings.Builder
	b.WriteString("\ufeff")
	b.WriteString(csvLine(st.header))
	for _, r := range records {
		row := []string{}
		for _, k := range recordFields {
			row = append(row, s(r[k]))
		}
		for _, k := range []string{"couponAmount", "entryKey", "outcome"} {
			row = append(row, s(r[k]))
		}
		b.WriteString(csvLine(row))
	}
	return b.String(), nil
}

// Preserve CRLF inside quoted fields exactly as the original Node exporter does.
// encoding/csv normalizes embedded CRLF, which can split a legacy row from its pending task.
func parseLegacyCSV(text string) ([][]string, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	rows := [][]string{}
	row := []string{}
	var cell strings.Builder
	quoted := false
	finish := func() {
		row = append(row, cell.String())
		cell.Reset()
		nonempty := false
		for _, v := range row {
			if v != "" {
				nonempty = true
			}
		}
		if nonempty {
			rows = append(rows, row)
		}
		row = nil
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '"':
			if quoted && i+1 < len(text) && text[i+1] == '"' {
				cell.WriteByte('"')
				i++
			} else {
				quoted = !quoted
			}
		case c == ',' && !quoted:
			row = append(row, cell.String())
			cell.Reset()
		case (c == '\r' || c == '\n') && !quoted:
			finish()
			if c == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
		default:
			cell.WriteByte(c)
		}
	}
	if quoted {
		return nil, fmt.Errorf("CSV 引号未闭合")
	}
	finish()
	return rows, nil
}
func (st *Store) readPlates() ([]M, error) {
	b, e := os.ReadFile(filepath.Join(st.dir, "plates.json"))
	if os.IsNotExist(e) {
		return []M{}, nil
	}
	if e != nil {
		return nil, e
	}
	var rows []M
	e = json.Unmarshal(bytes.TrimPrefix(b, []byte{239, 187, 191}), &rows)
	return rows, e
}
func (st *Store) upsertPlate(item M) error {
	st.plateMu.Lock()
	defer st.plateMu.Unlock()
	list, e := st.readPlates()
	if e != nil {
		return e
	}
	out := []M{item}
	for _, r := range list {
		if s(r["plate"]) != s(item["plate"]) {
			out = append(out, r)
		}
	}
	return writeJSON(filepath.Join(st.dir, "plates.json"), out)
}
func (st *Store) matchPlates(prefix string) ([]M, error) {
	st.plateMu.Lock()
	defer st.plateMu.Unlock()
	list, e := st.readPlates()
	out := []M{}
	for _, r := range list {
		if strings.HasPrefix(s(r["plate"]), prefix) {
			out = append(out, r)
			if len(out) >= 8 {
				break
			}
		}
	}
	return out, e
}
func (st *Store) migrateCSV() error {
	var value string
	e := st.db.QueryRow("SELECT value FROM meta WHERE key='csv-migrated'").Scan(&value)
	if e == nil {
		return nil
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	csvPath := filepath.Join(st.dir, "ledger.csv")
	queuePath := filepath.Join(st.dir, "feishu-pending.json")
	records := []Record{}
	pending := []Record{}
	for _, file := range []string{csvPath, queuePath} {
		b, e := os.ReadFile(file)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		b = bytes.TrimPrefix(b, []byte{239, 187, 191})
		if file == csvPath {
			rows, e := parseLegacyCSV(string(b))
			if e != nil {
				return fmt.Errorf("旧台账 CSV: %w", e)
			}
			for _, row := range rows[min(1, len(rows)):] {
				r := M{}
				for i, k := range recordFields {
					if i < len(row) {
						r[k] = row[i]
					} else {
						r[k] = ""
					}
				}
				records = append(records, r)
			}
		} else if e = json.Unmarshal(b, &pending); e != nil {
			return fmt.Errorf("旧补写队列: %w", e)
		}
		dir := filepath.Join(st.dir, "backups")
		if e = os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		if e = atomicWrite(filepath.Join(dir, fmt.Sprintf("%s.before-sqlite.%d.bak", filepath.Base(file), time.Now().UnixNano())), b); e != nil {
			return e
		}
	}
	return st.transaction(func(tx *sql.Tx) error {
		for _, r := range records {
			if e := putRecord(tx, r); e != nil {
				return e
			}
		}
		used := map[string]bool{}
		for _, r := range pending {
			for _, old := range records {
				id := s(old["localId"])
				match := !used[id]
				if s(r["localId"]) != "" {
					match = id == s(r["localId"])
				} else {
					for _, k := range recordFields[:9] {
						if s(old[k]) != s(r[k]) {
							match = false
							break
						}
					}
				}
				if match {
					r["localId"] = id
					used[id] = true
					break
				}
			}
			existing, e := getRecord(tx, s(r["localId"]))
			if e != nil {
				return e
			}
			if existing == nil {
				if e = putRecord(tx, r); e != nil {
					return e
				}
			}
			if e = addPending(tx, r); e != nil {
				return e
			}
		}
		for _, r := range records {
			if s(r["feishuState"]) == "PENDING" {
				if e := addPending(tx, r); e != nil {
					return e
				}
			}
		}
		_, e := tx.Exec("INSERT INTO meta(key,value) VALUES('csv-migrated',?)", `{"backend":"go"}`)
		return e
	})
}

func cloudRecordKey(r Record) string {
	if s(r["feishuTableId"]) == "" {
		return s(r["recordId"])
	}
	return s(r["feishuAppToken"]) + "\x00" + s(r["feishuTableId"]) + "\x00" + s(r["recordId"])
}
