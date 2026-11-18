package app

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type apiError struct{ Code, Message string }

func (e *apiError) Error() string { return e.Message }
func requestJSON(ctx context.Context, client *http.Client, method, target string, body any, headers map[string]string) (M, *http.Response, error) {
	var reader io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return nil, nil, e
		}
		reader = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, target, reader)
	if e != nil {
		return nil, nil, e
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, nil, e
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var data M
		_ = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&data)
		return data, res, fmt.Errorf("HTTP_%d", res.StatusCode)
	}
	var data M
	e = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&data)
	return data, res, e
}

type Parking interface {
	Coupon(context.Context, any) (M, error)
	Parking(context.Context, string, string, bool) (M, bool, string, error)
	Match(context.Context, string) ([]string, error)
	Use(context.Context, M) (M, error)
	LoggedIn() bool
}
type Keytop struct {
	cfg      KeytopConfig
	client   *http.Client
	mu       sync.Mutex
	at       time.Time
	mer, lot string
	cookies  map[string]string
	logged   atomic.Bool
}

func newKeytop(cfg KeytopConfig) *Keytop {
	return &Keytop{cfg: cfg, client: &http.Client{Timeout: time.Duration(cfg.TimeoutSec) * time.Second}, cookies: map[string]string{}}
}
func (k *Keytop) LoggedIn() bool { return k.logged.Load() }
func (k *Keytop) mergeCookies(res *http.Response) {
	if res != nil {
		for _, c := range res.Cookies() {
			k.cookies[c.Name] = c.Value
		}
	}
}
func (k *Keytop) login(ctx context.Context) error {
	if k.cfg.Username == "" || k.cfg.Password == "" {
		return &apiError{"NOT_CONFIGURED", "NO_CREDENTIAL"}
	}
	digest := md5.Sum([]byte(k.cfg.Password))
	data, res, e := requestJSON(ctx, k.client, "POST", k.cfg.BaseURL+"/mercoupon/user/login", M{"username": k.cfg.Username, "password": hex.EncodeToString(digest[:])}, nil)
	if e != nil {
		return &apiError{"LOGIN_FAILED", e.Error()}
	}
	if n(data["code"]) != 2000 {
		return &apiError{"LOGIN_FAILED", s(first(data["message"], "LOGIN_FAILED"))}
	}
	k.cookies = map[string]string{}
	k.mergeCookies(res)
	d := obj(data["data"])
	k.mer = s(d["mer"])
	k.lot = s(d["stcId"])
	k.at = time.Now()
	k.logged.Store(true)
	return nil
}
func (k *Keytop) request(ctx context.Context, method, path string, body any) (M, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		if k.at.IsZero() || time.Since(k.at) > 11*time.Hour {
			if e := k.login(ctx); e != nil {
				return nil, e
			}
		}
		cookies := []string{}
		for name, value := range k.cookies {
			cookies = append(cookies, name+"="+value)
		}
		data, res, e := requestJSON(ctx, k.client, method, k.cfg.BaseURL+path, body, map[string]string{"KT_LOT_ID": k.lot, "lotId": k.lot, "mer": k.mer, "Cookie": strings.Join(cookies, "; ")})
		if e != nil {
			return nil, &apiError{"NETWORK", e.Error()}
		}
		k.mergeCookies(res)
		if n(data["code"]) == 3000 && attempt == 0 {
			k.at = time.Time{}
			k.logged.Store(false)
			continue
		}
		return data, nil
	}
	return nil, &apiError{"LOGIN_FAILED", "会话刷新失败"}
}
func (k *Keytop) Coupon(ctx context.Context, id any) (M, error) {
	d, e := k.request(ctx, "GET", "/mercoupon/service/couponConfig/queryCouponByLot?pageNo=1&pageSize=20", nil)
	if e != nil {
		return nil, e
	}
	if n(d["code"]) != 2000 || d["data"] == nil {
		return nil, &apiError{"NETWORK", s(first(d["message"], "COUPON_FAILED"))}
	}
	list, ok := d["data"].([]any)
	if !ok {
		list = []any{d["data"]}
	}
	for _, c := range list {
		r := obj(c)
		if n(r["couponId"]) == n(id) {
			return r, nil
		}
	}
	return nil, &apiError{"COUPON_NOT_FOUND", "未找到配置的抵扣券，请检查券编号"}
}
func (k *Keytop) Parking(ctx context.Context, plate, lot string, noPlate bool) (M, bool, string, error) {
	d, e := k.request(ctx, "POST", "/mercoupon/service/couponUse/queryParking", M{"carPlateNum": plate, "stcLotId": lot, "isCardNo": noPlate})
	if e != nil {
		return nil, false, "", e
	}
	if n(d["code"]) != 2000 || d["data"] == nil {
		return nil, false, s(first(d["message"], "车辆不在场")), nil
	}
	return obj(d["data"]), true, "", nil
}
func (k *Keytop) Match(ctx context.Context, prefix string) ([]string, error) {
	d, e := k.request(ctx, "POST", "/mercoupon/service/parkingInfo/automaticMatchingCarPlateNum", M{"carPlateNum": prefix})
	if e != nil {
		return nil, e
	}
	out := []string{}
	if n(d["code"]) == 2000 {
		if list, ok := d["data"].([]any); ok {
			for _, v := range list {
				out = append(out, s(v))
			}
		}
	}
	return out, nil
}
func (k *Keytop) Use(ctx context.Context, input M) (M, error) {
	return k.request(ctx, "POST", "/mercoupon/service/couponUse/use", M{"carPlateNum": input["plate"], "couponId": n(input["couponId"]), "amount": n(input["amount"]), "stcLotId": input["stcLotId"], "remark": input["remark"], "isCardNo": input["isNoPlate"]})
}

type Cloud interface {
	Enabled() bool
	Add(context.Context, Record) (string, error)
	Update(context.Context, string, Record) error
	List(context.Context) ([]Record, error)
	Fields(context.Context) ([]string, error)
}
type Feishu struct {
	cfg     FeishuConfig
	client  *http.Client
	base    string
	mu      sync.Mutex
	token   string
	expiry  time.Time
	store   *Store
	routeMu sync.Mutex
	writeMu sync.Mutex
	routing feishuRouting
	initErr error
}

func newFeishu(cfg FeishuConfig) *Feishu {
	return &Feishu{cfg: cfg, client: &http.Client{Timeout: 30 * time.Second}, base: "https://open.feishu.cn/open-apis"}
}
func (f *Feishu) Enabled() bool {
	c := f.cfg
	return c.Enabled && c.AppID != "" && c.AppSecret != "" && c.AppToken != "" && c.TableID != ""
}
func (f *Feishu) getToken(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.token != "" && time.Now().Before(f.expiry) {
		return f.token, nil
	}
	d, response, e := requestJSON(ctx, f.client, "POST", f.base+"/auth/v3/tenant_access_token/internal", M{"app_id": f.cfg.AppID, "app_secret": f.cfg.AppSecret}, nil)
	if n(d["code"]) != 0 || response != nil && response.StatusCode == 429 {
		return "", feishuResponseError(d, response)
	}
	if e != nil {
		return "", e
	}
	f.token = s(d["tenant_access_token"])
	f.expiry = time.Now().Add(time.Duration(max(0, n(d["expire"])-120)) * time.Second)
	return f.token, nil
}
func (f *Feishu) request(ctx context.Context, method, path string, body any) (M, error) {
	if !f.Enabled() {
		return nil, fmt.Errorf("DISABLED")
	}
	token, e := f.getToken(ctx)
	if e != nil {
		return nil, e
	}
	d, response, e := requestJSON(ctx, f.client, method, f.base+path, body, map[string]string{"Authorization": "Bearer " + token})
	if n(d["code"]) != 0 {
		return nil, feishuResponseError(d, response)
	}
	if e != nil {
		if response != nil && response.StatusCode == 429 {
			return nil, feishuResponseError(d, response)
		}
		return nil, e
	}
	return obj(d["data"]), nil
}
func (f *Feishu) tablePath() string {
	return "/bitable/v1/apps/" + url.PathEscape(f.cfg.AppToken) + "/tables/" + url.PathEscape(f.cfg.TableID)
}
func toFields(r Record, fm map[string]string) M {
	fields := M{}
	for _, p := range [][2]string{{"roomNo", "roomNo"}, {"plate", "plate"}, {"staff", "staff"}, {"couponName", "coupon"}, {"duration", "duration"}, {"status", "status"}, {"remark", "remark"}} {
		fields[fm[p[1]]] = s(r[p[0]])
	}
	if t, ok := parseTime(r["time"]); ok {
		fields[fm["date"]] = t.UnixMilli()
	}
	if v, e := strconv.ParseFloat(s(r["money"]), 64); e == nil {
		fields[fm["money"]] = v
	}
	return fields
}
func richText(v any) string {
	switch x := v.(type) {
	case []any:
		out := ""
		for _, v := range x {
			out += richText(v)
		}
		return out
	case map[string]any:
		return s(first(x["text"], x["name"]))
	}
	return s(v)
}
func fromFields(row M, fm map[string]string) Record {
	fields := obj(row["fields"])
	r := M{"feishuState": "SYNCED", "recordId": s(row["record_id"]), "time": ""}
	for _, p := range [][2]string{{"roomNo", "roomNo"}, {"plate", "plate"}, {"staff", "staff"}, {"couponName", "coupon"}, {"money", "money"}, {"duration", "duration"}, {"status", "status"}, {"remark", "remark"}} {
		r[p[0]] = richText(fields[fm[p[1]]])
	}
	rawDate := fields[fm["date"]]
	switch rawDate.(type) {
	case string, float64, int, int64, json.Number:
	default:
		rawDate = richText(rawDate)
	}
	if t, ok := parseTime(rawDate); ok {
		r["time"] = t.In(time.Local).Format("2006-01-02 15:04")
	}
	return r
}
func (f *Feishu) Add(ctx context.Context, r Record) (string, error) {
	return f.addRouted(ctx, r)
}
func (f *Feishu) Update(ctx context.Context, id string, r Record) error {
	if app := s(r["feishuAppToken"]); app != "" && app != f.cfg.AppToken {
		return fmt.Errorf("此记录属于其他多维表格，请恢复原飞书配置后补写修正")
	}
	fields := M{}
	for _, k := range []string{"roomNo", "plate", "status", "remark", "duration"} {
		if v, ok := r[k]; ok {
			fields[f.cfg.FieldMap[k]] = s(v)
		}
	}
	if v, e := strconv.ParseFloat(s(r["money"]), 64); e == nil {
		fields[f.cfg.FieldMap["money"]] = v
	}
	table := s(first(r["feishuTableId"], f.cfg.TableID))
	_, e := f.request(ctx, "PUT", f.pathFor(table)+"/records/"+url.PathEscape(id), M{"fields": fields})
	if e == nil {
		return f.clearSyncError()
	}
	f.pauseForError(e)
	return e
}
func (f *Feishu) Fields(ctx context.Context) ([]string, error) {
	fields, e := f.pagedItems(ctx, f.tablePath()+"/fields")
	if e != nil {
		return nil, e
	}
	out := []string{}
	for _, field := range fields {
		out = append(out, s(field["field_name"]))
	}
	return out, nil
}
func (f *Feishu) List(ctx context.Context) ([]Record, error) {
	if !f.Enabled() {
		return []Record{}, nil
	}
	out := []Record{}
	if f.readsPaused() {
		return nil, fmt.Errorf("%s", f.routeSnapshot().Error)
	}
	if f.initErr != nil {
		return nil, f.initErr
	}
	for _, table := range f.routeSnapshot().Tables {
		token := ""
		seen := map[string]bool{}
		for {
			path := f.pathFor(table.ID) + "/records?page_size=500"
			if token != "" {
				path += "&page_token=" + url.QueryEscape(token)
			}
			d, e := f.request(ctx, "GET", path, nil)
			if e != nil {
				f.pauseForError(e)
				return nil, e
			}
			if list, ok := d["items"].([]any); ok {
				for _, v := range list {
					r := fromFields(obj(v), f.cfg.FieldMap)
					r["feishuTableId"] = table.ID
					r["feishuAppToken"] = f.cfg.AppToken
					r["feishuRootTableId"] = f.cfg.TableID
					out = append(out, r)
				}
			}
			if d["has_more"] != true {
				break
			}
			token = s(d["page_token"])
			if token == "" || seen[token] {
				return nil, fmt.Errorf("飞书分页令牌无效")
			}
			seen[token] = true
		}
	}
	if f.routeSnapshot().ErrorCode != 0 {
		if err := f.clearSyncError(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
