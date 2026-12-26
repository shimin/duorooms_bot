package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientReport(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec(`
 insert into member(id,name,role,registered) values(6,'Admin','admin',now());
 update member set tier='vip', phone='+70000000000' where id=2;
 insert into shifts(id,day,slot,starts,ends) values (990,'2001-01-05',2,'2001-01-05 18:00+03','2001-01-06 03:00+03');
 insert into visits(uid,desk,started,ended,paid,payment,paid_shift) values
 (2,1,'2001-01-05 16:00+03','2001-01-06 00:01+03',80000,'card',990),
 (3,1,now(),now(),555,'cash',1),(2,2,now(),null,null,null,null);
 insert into orders(visit,shift_id,item,tea,hookah_price,tea_price,tier,promo,state) values
 (1,1,'hookah','',80000,0,'top',true,'served'),
 (1,1,'tea','green',0,10000,'top',true,'served'),
 (1,1,'tea','black',0,10000,'top',true,'cancelled');
 insert into visits(uid,desk,ended,paid,payment,paid_shift)
 select 2,1,now(),15000,'cash',1 from generate_series(1,101)`)
	check(t, err)
	for _, uid := range []int{1, 2, 3, 4, 5, 6} {
		_, err = a.db.Exec("insert into sessions values($1,$2,'web',now()+interval '10 minutes')", digest(fmt.Sprint(uid)), uid)
		check(t, err)
	}
	get := func(id int, extra string, status int) string {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/client-report?uid=2"+extra, nil)
		r.AddCookie(&http.Cookie{Name: a.cookie(), Value: fmt.Sprint(id)})
		w := httptest.NewRecorder()
		a.router().ServeHTTP(w, r)
		if w.Code != status || strings.Contains(w.Body.String(), "70000000000") {
			t.Fatalf("uid=%d code=%d %s", id, w.Code, w.Body.String()[:min(120, w.Body.Len())])
		}
		return w.Body.String()
	}
	get(0, "", 401)
	for _, uid := range []int{3, 4, 5} {
		get(uid, "", 403)
	}
	get(1, "&from=2026-02-31", 400)
	get(1, "&from=2026-12-01&to=2026-01-01", 400)
	for _, uid := range []int{1, 2, 6} {
		var report struct {
			Count, Paid, Average, Promotion, Discount int
			Receipts                                  []struct {
				Day   string
				Items []struct{ State, Tier string }
			}
		}
		check(t, json.Unmarshal([]byte(get(uid, "", 200)), &report))
		if report.Count != 102 || report.Paid != 1595000 || report.Average != 15637 || len(report.Receipts) != 102 {
			t.Fatal("incomplete or duplicated receipts", report.Count, report.Paid, report.Average)
		}
		check(t, json.Unmarshal([]byte(get(uid, "&from=2001-01-05&to=2001-01-05", 200)), &report))
		if report.Count != 1 || report.Paid != 80000 || report.Promotion != 10000 || report.Discount != 15000 || len(report.Receipts[0].Items) != 3 || report.Receipts[0].Items[0].Tier != "top" || report.Receipts[0].Items[2].State != "cancelled" {
			t.Fatal(report)
		}
	}
	_, err = a.db.Exec("update member set registered=null where id=1")
	check(t, err)
	check(t, a.init())
	get(1, "", 401)
}
