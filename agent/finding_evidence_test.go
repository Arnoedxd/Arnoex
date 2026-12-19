package agent

import "testing"

// severityEvidenceNote 的口径：只对 critical/high 提醒，且必须是**非阻塞**判断。
func TestSeverityEvidenceNote(t *testing.T) {
	cases := []struct {
		name     string
		severity string
		evidence string
		want     bool // true = 应给出提醒
	}{
		{
			name:     "low/medium 一律不提醒",
			severity: "medium",
			evidence: "",
			want:     false,
		},
		{
			name:     "high + 空证据 → 提醒",
			severity: "high",
			evidence: "",
			want:     true,
		},
		{
			name:     "critical + 极短证据 → 提醒",
			severity: "critical",
			evidence: "看起来可注入",
			want:     true,
		},
		{
			name:     "high + 命令回显 → 不提醒",
			severity: "high",
			evidence: "GET /ping?host=127.0.0.1;id HTTP/1.1\n\nHTTP/1.1 200 OK\nuid=0(root) gid=0(root) groups=0(root)",
			want:     false,
		},
		{
			name:     "critical + sqlmap 输出 → 不提醒",
			severity: "critical",
			evidence: "sqlmap identified the following injection point:\nParameter: id (GET)\n    Type: boolean-based blind\n    DBMS: MySQL >= 5.0",
			want:     false,
		},
		{
			name:     "high + 大段文字但无回显样内容 → 提醒",
			severity: "high",
			evidence: "该接口的版本号与 CVE 描述一致，从更新日志推断应该存在反序列化问题，建议尽快修复，影响范围可能很大。",
			want:     true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := severityEvidenceNote(c.severity, c.evidence)
			if (got != "") != c.want {
				t.Fatalf("severity=%s evidence=%q → %q（期望有提醒=%v）", c.severity, c.evidence, got, c.want)
			}
		})
	}
}

// 纪律文本必须真的挂在 guidance 上，否则等于没移植。
func TestEvidenceDisciplineGuidanceWired(t *testing.T) {
	if evidenceDisciplineGuidance == "" {
		t.Fatal("evidenceDisciplineGuidance 不能为空")
	}
	// 关键判据必须出现在文本里：L3 门槛 + 安全机制 vs 外部约束。
	for _, want := range []string{"L3", "L1", "安全机制", "外部运维约束", "观察 ≠ 推断"} {
		if !contains(evidenceDisciplineGuidance, want) {
			t.Errorf("纪律文本缺少关键判据 %q", want)
		}
	}
	if findingGateGuidance == "" || !contains(findingGateGuidance, "L3") {
		t.Error("findingGateGuidance 必须提醒 L3 门槛")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
