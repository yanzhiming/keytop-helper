package app

import (
	"net/http/httptest"
	"testing"
)

func TestSuccessfulValidVehicleIdentityCannotBeEdited(t *testing.T) {
	for _, patch := range []M{{}, {"outcome": ""}, {"staff": ""}, {"mode": "noplate", "plate": "WPC12345", "remark": "无牌车"}} {
		a, p, _ := fixture(t)
		row := sample(patch)
		mustSave(t, a, row, false)
		check(t, !canEditVehicle(row, a.cfg.Labels["success"]), "unexpected permission", patch)
		for _, change := range []M{{"mode": "plate", "plate": "京B12345"}, {"mode": "noplate", "code": "WPCNEW"}} {
			change["localId"] = row["localId"]
			change["actor"] = "tester"
			change["reason"] = "test"
			change["roomNo"] = "changed"
			result, e := a.edit(change, false)
			check(t, e == nil && s(result["code"]) == "PLATE_LOCKED", result, e)
			saved := get(t, a, s(row["localId"]))
			check(t, s(saved["plate"]) == s(row["plate"]) && s(saved["roomNo"]) == s(row["roomNo"]), "partial update")
		}
		result, e := a.edit(M{"localId": row["localId"], "actor": "tester", "roomNo": "1001", "reason": "核对房间号"}, false)
		check(t, e == nil && result["ok"] == true && s(obj(result["record"])["roomNo"]) == "1001", result, e)
		audit, e := a.store.audit(s(row["localId"]))
		check(t, e == nil && s(audit[0]["reason"]) == "核对房间号", audit, e)
		check(t, p.count() == 0, "correction must not redeem")
	}
}
func TestAbnormalSuccessfulPlateCanBeCorrectedThenLocks(t *testing.T) {
	for _, plate := range []string{"浙A12345 已", "", "ABC123"} {
		a, p, _ := fixture(t)
		row := sample(M{"plate": plate})
		mustSave(t, a, row, false)
		req := httptest.NewRequest("GET", "http://127.0.0.1:8721/api/records?scope=all", nil)
		state, e := a.route(req, M{})
		check(t, e == nil, state, e)
		check(t, state["records"].([]Record)[0]["canEditPlate"] == true, state)
		result, e := a.edit(M{"localId": row["localId"], "actor": "tester", "plate": "浙A12345", "reason": "修正历史异常"}, false)
		check(t, e == nil && result["ok"] == true, result, e)
		result, e = a.edit(M{"localId": row["localId"], "actor": "tester", "plate": "京B12345", "reason": "再修改"}, false)
		check(t, e == nil && s(result["code"]) == "PLATE_LOCKED", result, e)
		state, e = a.route(req, M{})
		check(t, e == nil && state["records"].([]Record)[0]["canEditPlate"] == false, state, e)
		check(t, p.count() == 0, "correction must not redeem")
	}
}
