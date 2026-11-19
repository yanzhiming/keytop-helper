package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

var platePatterns []*regexp.Regexp
var loosePlatePatterns []*regexp.Regexp

func init() {
	b, _ := assets.ReadFile("shared/plate-types.json")
	var def struct {
		Provinces string
		Types     []struct{ Pattern string }
	}
	if e := json.Unmarshal(b, &def); e != nil {
		panic(e)
	}
	for _, t := range def.Types {
		p := strings.ReplaceAll(t.Pattern, "{P}", "["+def.Provinces+"]")
		platePatterns = append(platePatterns, regexp.MustCompile(p))
		loosePlatePatterns = append(loosePlatePatterns, regexp.MustCompile(strings.TrimSuffix(strings.TrimPrefix(p, "^"), "$")))
	}
}

var normalStrip = regexp.MustCompile(`[\s._\-·•]`)

func normalizePlate(v any) string { return normalStrip.ReplaceAllString(strings.ToUpper(s(v)), "") }
func validPlate(v string) bool {
	for _, p := range platePatterns {
		if p.MatchString(v) {
			return true
		}
	}
	return false
}
func parseTime(v any) (time.Time, bool) {
	text := strings.TrimSpace(s(v))
	if text == "" {
		return time.Time{}, false
	}
	if regexp.MustCompile(`^\d{10,13}$`).MatchString(text) {
		num := n(v)
		if num > 1e12 {
			return time.UnixMilli(int64(num)), true
		}
		if num > 1e9 {
			return time.UnixMilli(int64(num * 1000)), true
		}
	}
	text = strings.ReplaceAll(text, "：", ":")
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-1-2 15:4", "2006/1/2 15:04:05", "2006/1/2 15:04", "2006.1.2 15:04", "2006-01-02", "2006/1/2"} {
		if t, e := time.ParseInLocation(layout, text, time.Local); e == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
func entryTime(car M) (time.Time, bool) {
	for _, k := range []string{"comeTime", "inTime", "carInTime", "carComeTime", "inTimeStr", "entryTime", "inParkTime", "parkInTime", "startTime"} {
		if t, ok := parseTime(car[k]); ok && !t.After(time.Now()) {
			return t, true
		}
	}
	return time.Time{}, false
}
func hash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func entryKey(plate string, noPlate bool, lot string, car M) string {
	t, ok := entryTime(car)
	if !ok {
		return ""
	}
	mode := "plate"
	if noPlate {
		mode = "code"
	}
	return hash([]any{lot, mode, plate, t.UnixMilli()})
}
func calculate(car M, unit, max, stock any) M {
	start, hasStart := entryTime(car)
	minutes := float64(-1)
	if hasStart {
		minutes = time.Since(start).Minutes()
	}
	if minutes < 0 {
		for _, k := range []string{"parkingTime", "parkTime", "stopTime", "parkMinutes", "parkingMinutes", "duration"} {
			v := n(car[k])
			if v > 0 && v < 86400 {
				minutes = v
				break
			}
		}
	}
	if minutes < 0 && s(car["elapsedTime"]) != "" {
		text := s(car["elapsedTime"])
		total := 0.
		found := false
		for _, p := range []struct {
			unit   string
			factor float64
		}{{"天", 1440}, {"小时", 60}, {"分钟", 1}} {
			m := regexp.MustCompile(`(\d+)\s*` + p.unit).FindStringSubmatch(text)
			if len(m) > 1 {
				total += n(m[1]) * p.factor
				found = true
			}
		}
		if found {
			minutes = total
		}
	}
	hours := n(unit)
	if hours <= 0 {
		hours = 24
	}
	once := math.Floor(n(max))
	if once <= 0 {
		once = 30
	}
	var inventory any
	if stock != nil && s(stock) != "" {
		if f, e := json.Number(s(stock)).Float64(); e == nil {
			inventory = math.Max(0, math.Floor(f))
		}
	}
	auto := minutes > 0
	need := 1.
	var elapsed any
	if auto {
		need = math.Max(1, math.Ceil(minutes/(hours*60)))
		elapsed = math.Round(minutes/60*10) / 10
	}
	amount := math.Min(need, once)
	warnings := []string{}
	if need > once {
		warnings = append(warnings, fmt.Sprintf("本次需 %v 张，单次最多 %v 张，无法完整覆盖本次停车", need, once))
	}
	if inventory != nil && n(inventory) < amount {
		warnings = append(warnings, fmt.Sprintf("当前仅剩 %v 张，本次需 %v 张", inventory, amount))
	}
	var startMS any
	if hasStart {
		startMS = start.UnixMilli()
	}
	return M{"amount": amount, "need": need, "hours": elapsed, "auto": auto, "hoursPerCoupon": hours, "totalHours": amount * hours, "onceMax": once, "inventory": inventory, "blocked": len(warnings) > 0, "warnings": warnings, "entryTime": startMS}
}
func duplicate(records []Record, plate, key, label string) M {
	for _, r := range records {
		if s(r["plate"]) == plate && contains([]string{"UNKNOWN", "PROCESSING"}, s(r["outcome"])) {
			return M{"record": r, "unresolved": true}
		}
	}
	for _, r := range records {
		if s(r["plate"]) != plate || s(r["status"]) != label {
			continue
		}
		match := strings.HasPrefix(s(r["time"]), day())
		if key != "" && s(r["entryKey"]) != "" {
			match = s(r["entryKey"]) == key
		}
		if match {
			return M{"record": r, "unresolved": false}
		}
	}
	return nil
}
func noPlateRecord(r Record) bool {
	if mode := s(r["mode"]); mode != "" {
		return mode == "noplate"
	}
	return strings.Contains(s(r["remark"]), "无牌车") || strings.HasPrefix(strings.ToUpper(s(r["plate"])), "WPC")
}
func inspectRecord(r Record) []M {
	issues := []M{}
	plate := s(r["plate"])
	noPlate := noPlateRecord(r)
	if strings.TrimSpace(plate) == "" {
		issues = append(issues, M{"code": "MISSING_PLATE", "message": "缺少车牌或无牌车编码"})
	} else if noPlate && len([]rune(plate)) > 20 {
		issues = append(issues, M{"code": "INVALID_CODE", "message": "无牌车编码长度异常"})
	} else if !noPlate && !validPlate(normalizePlate(plate)) {
		candidates := map[string]bool{}
		for _, p := range loosePlatePatterns {
			for _, v := range p.FindAllString(normalizePlate(plate), -1) {
				candidates[v] = true
			}
		}
		top := []string{}
		for v := range candidates {
			embedded := false
			for other := range candidates {
				if other != v && strings.Contains(other, v) {
					embedded = true
				}
			}
			if !embedded {
				top = append(top, v)
			}
		}
		suggestion := ""
		if len(top) == 1 {
			suggestion = top[0]
		}
		issues = append(issues, M{"code": "INVALID_PLATE", "message": "车牌包含多余字符或格式异常", "suggestion": suggestion})
	}
	if strings.TrimSpace(s(r["staff"])) == "" {
		issues = append(issues, M{"code": "MISSING_STAFF", "message": "缺少登记人"})
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$`).MatchString(s(r["time"])) {
		issues = append(issues, M{"code": "INVALID_TIME", "message": "登记时间格式异常"})
	}
	return issues
}
func annotate(records []Record) []Record {
	counts := map[string]int{}
	key := func(r Record) string { return hash([]any{r["time"], r["plate"], r["staff"], r["status"]}) }
	for _, r := range records {
		counts[key(r)]++
	}
	out := []Record{}
	for _, r := range records {
		r = clone(r)
		issues := inspectRecord(r)
		if counts[key(r)] > 1 {
			issues = append(issues, M{"code": "POSSIBLE_DUPLICATE", "message": "同一分钟存在相同车辆和登记人的记录，请核对"})
		}
		r["issues"] = issues
		out = append(out, r)
	}
	return out
}
func filterRecords(records []Record, f map[string]string, label string) []Record {
	out := []Record{}
	q := strings.ToUpper(strings.TrimSpace(f["q"]))
	from := strings.ReplaceAll(f["from"], "T", " ")
	to := strings.ReplaceAll(f["to"], "T", " ")
	if to != "" {
		if len(to) == 10 {
			to += " 23:59:59"
		} else if len(to) == 16 {
			to += ":59"
		}
	}
	for _, r := range records {
		if q != "" && !strings.Contains(strings.ToUpper(s(r["plate"])+"\x00"+s(r["roomNo"])+"\x00"+s(r["remark"])), q) {
			continue
		}
		if f["staff"] != "" && s(r["staff"]) != f["staff"] {
			continue
		}
		if from != "" && s(r["time"]) < from || to != "" && s(r["time"]) > to {
			continue
		}
		status, outcome := s(r["status"]), s(r["outcome"])
		if f["status"] == "success" && status != label || f["status"] == "failed" && (status == label || contains([]string{"UNKNOWN", "PROCESSING"}, outcome)) || f["status"] == "unknown" && outcome != "UNKNOWN" {
			continue
		}
		if f["sync"] != "" && s(r["feishuState"]) != f["sync"] {
			continue
		}
		if f["anomalies"] == "1" && len(r["issues"].([]M)) == 0 {
			continue
		}
		out = append(out, r)
	}
	return out
}
func summary(records []Record, label string) M {
	result := M{}
	for _, k := range []string{"total", "success", "failed", "unknown", "processing", "pending", "coupons", "unknownCouponRecords", "anomalies"} {
		result[k] = 0.
	}
	staff := map[string]M{}
	inc := func(m M, k string, v float64) { m[k] = n(m[k]) + v }
	for _, r := range records {
		inc(result, "total", 1)
		success := s(r["status"]) == label
		unknown := s(r["outcome"]) == "UNKNOWN"
		processing := s(r["outcome"]) == "PROCESSING"
		if success {
			inc(result, "success", 1)
			if amount := n(r["couponAmount"]); amount > 0 && math.Trunc(amount) == amount {
				inc(result, "coupons", amount)
			} else {
				inc(result, "unknownCouponRecords", 1)
			}
		} else if !unknown && !processing {
			inc(result, "failed", 1)
		}
		if unknown {
			inc(result, "unknown", 1)
		}
		if processing {
			inc(result, "processing", 1)
		}
		if s(r["feishuState"]) == "PENDING" {
			inc(result, "pending", 1)
		}
		if issues, ok := r["issues"].([]M); ok && len(issues) > 0 {
			inc(result, "anomalies", 1)
		}
		name := s(first(r["staff"], "未填写"))
		if staff[name] == nil {
			staff[name] = M{"staff": name, "total": 0., "success": 0., "pending": 0., "unknown": 0.}
		}
		st := staff[name]
		inc(st, "total", 1)
		if success {
			inc(st, "success", 1)
		}
		if unknown {
			inc(st, "unknown", 1)
		}
		if s(r["feishuState"]) == "PENDING" {
			inc(st, "pending", 1)
		}
	}
	names := []string{}
	for name := range staff {
		names = append(names, name)
	}
	sort.Strings(names)
	rows := []M{}
	for _, name := range names {
		rows = append(rows, staff[name])
	}
	result["byStaff"] = rows
	return result
}

// Successful, valid registrations keep their vehicle identity. Missing or
// malformed plates can still be corrected; other anomalies do not unlock it.
func canEditVehicle(r Record, successLabel string) bool {
	if contains([]string{"PROCESSING", "UNKNOWN"}, s(r["outcome"])) {
		return false
	}
	for _, issue := range inspectRecord(r) {
		if contains([]string{"MISSING_PLATE", "INVALID_PLATE", "INVALID_CODE"}, s(issue["code"])) {
			return true
		}
	}
	return s(r["outcome"]) != "SUCCESS" && s(r["status"]) != successLabel
}
