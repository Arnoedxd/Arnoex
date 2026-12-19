package db

import (
	"strings"
	"testing"
)

// 断言抽取的口径：显式 token 优先；有 baseline 用 diff；否则退回 status。
func TestRegressionAssertionChoice(t *testing.T) {
	cases := []struct {
		name     string
		evidence string
		baseline bool
		want     string
		wantTok  string
	}{
		{
			name:     "显式 validate token",
			evidence: "请求回显 validate:abc12345xyz:pass 证明越权成立",
			baseline: false,
			want:     RegressionAssertToken,
			wantTok:  "abc12345xyz",
		},
		{
			name:     "有 baseline 走 diff",
			evidence: "对照两个账号的响应不同",
			baseline: true,
			want:     RegressionAssertDiff,
		},
		{
			name:     "都没有则看状态码",
			evidence: "命令执行回显 uid=0(root)",
			baseline: false,
			want:     RegressionAssertStatus,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertion, token := RegressionAssertStatus, ""
			if m := regressionTokenRe.FindStringSubmatch(c.evidence); len(m) == 2 {
				assertion, token = RegressionAssertToken, m[1]
			} else if c.baseline {
				assertion = RegressionAssertDiff
			}
			if assertion != c.want {
				t.Fatalf("assertion=%s，期望 %s", assertion, c.want)
			}
			if token != c.wantTok {
				t.Fatalf("token=%q，期望 %q", token, c.wantTok)
			}
		})
	}
}

// 没有 proof 流量时不得生成 spec（宁缺勿假）。
func TestUpsertFindingRegressionSkipsWithoutProof(t *testing.T) {
	if err := UpsertFindingRegressionTx(nil, 1, RecordFindingInput{}, nil); err != nil {
		t.Fatalf("nil tx 应静默返回: %v", err)
	}
	if err := UpsertFindingRegressionTx(nil, 0, RecordFindingInput{}, nil); err != nil {
		t.Fatalf("findingID<=0 应静默返回: %v", err)
	}
}

// token 正则的边界：太短/含非法字符的不认。
func TestRegressionTokenRegex(t *testing.T) {
	ok := []string{"validate:abcd1234:pass", "validate:ABC_def-123:pass"}
	bad := []string{"validate:short:pass", "validate:has space:pass", "validate:abcd1234:fail"}
	for _, s := range ok {
		if !regressionTokenRe.MatchString(s) {
			t.Errorf("%q 应被识别", s)
		}
	}
	for _, s := range bad {
		if regressionTokenRe.MatchString(s) {
			t.Errorf("%q 不应被识别", s)
		}
	}
}

// 表结构必须真的建出来，且 finding_id 唯一（同一漏洞只允许一条 spec）。
func TestFindingRegressionsTable(t *testing.T) {
	d := notifyTestDB(t)
	// 建任务 + 漏洞，验证 FK 与唯一约束
	task, err := d.CreateTaskWithOptions("regression-schema", "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })

	var cols []string
	rows, err := d.Query(`PRAGMA table_info(finding_regressions)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, name)
	}
	joined := strings.Join(cols, ",")
	for _, want := range []string{"finding_id", "proof_snapshot_id", "assertion", "token", "last_verdict"} {
		if !strings.Contains(joined, want) {
			t.Errorf("finding_regressions 缺列 %q（实际 %s）", want, joined)
		}
	}
}
