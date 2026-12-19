package server

import "testing"

// goalGateCheck 的边界：显式豁免、长度下限、目标标识三类判定。
func TestGoalGateCheck(t *testing.T) {
	cases := []struct {
		name string
		goal string
		ok   bool
	}{
		{
			name: "合格：带 URL 且说清验收",
			goal: "对 https://demo.example.com 的登录接口做越权测试，确认普通用户能否读取他人订单，成功标准是拿到他人订单号与金额回显。",
			ok:   true,
		},
		{
			name: "合格：带 IP:端口",
			goal: "对 10.0.0.5:8080 上的管理后台做未授权访问验证，确认未登录即可进入后台首页，并记录返回状态码与页面标题。",
			ok:   true,
		},
		{
			name: "合格：显式 targetless",
			goal: "[targetless] 只分析我提供的那份 nginx 配置文本，找出其中可能导致目录穿越的 location 规则并给出修复建议，不需要任何联网探测。",
			ok:   true,
		},
		{
			name: "不合格：太短",
			goal: "对 example.com 做渗透",
			ok:   false,
		},
		{
			name: "不合格：够长但没有目标",
			goal: "请对这个项目做一次尽可能全面的安全测试，把所有能发现的问题都找出来并整理成一份可以交付给客户的中文报告，报告里要包含复现步骤和修复建议。",
			ok:   false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := goalGateCheck(c.goal)
			if c.ok && err != nil {
				t.Fatalf("期望通过，实际报错: %v", err)
			}
			if !c.ok && err == nil {
				t.Fatal("期望被拦下，实际通过")
			}
		})
	}
}
