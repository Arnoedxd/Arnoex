package db

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 重放的三种判定都必须真的能出结论：status 一致 = reproduced，token 消失 = fixed，
// 目标不可达 = inconclusive（绝不等于"修好了"）。
func TestReplayFindingRegression(t *testing.T) {
	ctx := context.Background()

	newSpec := func(t *testing.T, d *DB, srvURL, assertion, token string, status int) int64 {
		t.Helper()
		task, err := d.CreateTaskWithOptions("replay", "goal", TaskCreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.DeleteTask(task.ID) })

		// 直接插一条 finding + spec（绕过流量绑定，专测重放逻辑）。
		// 每个子测试用唯一快照 id：同一个 DB 里 snapshot.id 是主键。
		snapID := fmt.Sprintf("snap-%d", time.Now().UnixNano())
		var findingID int64
		if err := d.QueryRow(`INSERT INTO findings(task_id,vulnclass,name,severity,summary,evidence,worker)
VALUES($1,'test','replay-finding','high','s','e','w') RETURNING id`, task.ID).Scan(&findingID); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(`INSERT INTO finding_regressions(
finding_id,task_id,vulnclass,proof_snapshot_id,method,url,assertion,expected_status,token)
VALUES($1,$2,'test','', 'GET',$3,$4,$5,$6)`, findingID, task.ID, srvURL, assertion, status, token); err != nil {
			t.Fatal(err)
		}
		// 快照里必须有请求头，否则会被判 not_replayable
		if _, err := d.Exec(`INSERT INTO traffic_evidence_snapshots(
id,source_traffic_id,captured_at,url,method,status,req_head,resp_head,req_hash,resp_hash,req_len,resp_len)
VALUES($3,'tr-1',0,$1,'GET',$2,'GET / HTTP/1.1'||char(13)||char(10)||'Host: x','', 'h','rh',0,0)`,
			srvURL, status, snapID); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(`UPDATE finding_regressions SET proof_snapshot_id=$2 WHERE finding_id=$1`, findingID, snapID); err != nil {
			t.Fatal(err)
		}
		return findingID
	}

	t.Run("status 一致 → reproduced", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(500)
		}))
		defer srv.Close()
		d := notifyTestDB(t)
		fid := newSpec(t, d, srv.URL, RegressionAssertStatus, "", 500)
		res, err := d.ReplayFindingRegression(ctx, fid, srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		if res.Verdict != RegressionReproduced {
			t.Fatalf("verdict=%s，期望 reproduced（note=%s）", res.Verdict, res.Note)
		}
	})

	t.Run("status 变化 → fixed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(200)
		}))
		defer srv.Close()
		d := notifyTestDB(t)
		fid := newSpec(t, d, srv.URL, RegressionAssertStatus, "", 500)
		res, err := d.ReplayFindingRegression(ctx, fid, srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		if res.Verdict != RegressionFixed {
			t.Fatalf("verdict=%s，期望 fixed", res.Verdict)
		}
	})

	t.Run("token 仍在 → reproduced；token 消失 → fixed", func(t *testing.T) {
		present := true
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if present {
				_, _ = w.Write([]byte("leaked:abc12345xyz:ok"))
				return
			}
			_, _ = w.Write([]byte("denied"))
		}))
		defer srv.Close()
		d := notifyTestDB(t)
		fid := newSpec(t, d, srv.URL, RegressionAssertToken, "abc12345xyz", 200)

		res, err := d.ReplayFindingRegression(ctx, fid, srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		if res.Verdict != RegressionReproduced {
			t.Fatalf("verdict=%s，期望 reproduced", res.Verdict)
		}

		present = false
		res, err = d.ReplayFindingRegression(ctx, fid, srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		if res.Verdict != RegressionFixed {
			t.Fatalf("verdict=%s，期望 fixed", res.Verdict)
		}
	})

	t.Run("目标不可达 → inconclusive（不能算修好了）", func(t *testing.T) {
		d := notifyTestDB(t)
		fid := newSpec(t, d, "http://127.0.0.1:1/never", RegressionAssertStatus, "", 500)
		res, err := d.ReplayFindingRegression(ctx, fid, &http.Client{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Verdict != RegressionInconclusive {
			t.Fatalf("verdict=%s，期望 inconclusive", res.Verdict)
		}
	})

	t.Run("没有 spec → 报错而不是猜", func(t *testing.T) {
		d := notifyTestDB(t)
		if _, err := d.ReplayFindingRegression(ctx, 999999, nil); err == nil {
			t.Fatal("无 spec 时应返回错误")
		}
	})
}

// 带请求体的 POST 不可自动重放：必须明确标 not_replayable，而不是拿空 body 去请求。
func TestReplaySkipsBodiedRequest(t *testing.T) {
	d := notifyTestDB(t)
	task, err := d.CreateTaskWithOptions("replay-body", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })

	var fid int64
	if err := d.QueryRow(`INSERT INTO findings(task_id,vulnclass,name,severity,summary,evidence,worker)
VALUES($1,'test','f','high','s','e','w') RETURNING id`, task.ID).Scan(&fid); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO traffic_evidence_snapshots(
id,source_traffic_id,captured_at,url,method,status,req_head,resp_head,req_hash,resp_hash,req_len,resp_len)
VALUES('snap-post','tr-2',0,'http://127.0.0.1:1/x','POST',200,'POST /x HTTP/1.1'||char(13)||char(10)||'Host: x','', 'h','rh',42,0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO finding_regressions(
finding_id,task_id,vulnclass,proof_snapshot_id,method,url,assertion,expected_status)
VALUES($1,$2,'test','snap-post','POST','http://127.0.0.1:1/x','status',200)`, fid, task.ID); err != nil {
		t.Fatal(err)
	}
	res, err := d.ReplayFindingRegression(context.Background(), fid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != RegressionNotReplayable {
		t.Fatalf("verdict=%s，期望 not_replayable（带 body 的请求不能自动重放）", res.Verdict)
	}
	if !strings.Contains(res.Note, "请求体") {
		t.Fatalf("说明里要写清原因，实际: %s", res.Note)
	}
}
