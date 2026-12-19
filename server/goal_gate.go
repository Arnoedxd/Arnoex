package server

import (
	"errors"
	"regexp"
	"strings"
)

// Ambiguity gate for task goals (ported from BaaRai/ARTEX server/goal_gate.go).
//
// 为什么需要：建任务时如果不要求目标里出现**具体目标对象**，planner 会拿一个空泛的
// 目标去派 worker，而 worker 只能自己找一个"看起来相关"的资产开打 —— 实际跑出来的
// 就是"打了不相关的站"。本地踩过的等价场景：任务目标只有一句"对 example.com 做渗透"，
// 既没有域名也没有"什么叫成功"，于是前几轮全花在猜目标上。
//
// 规则顺序：显式豁免 → 长度下限 → 必须出现目标标识（URL / 域名 / IPv4 /
// localhost:port / 绝对路径）。确实要做"纯材料分析"的任务，在目标里写
// [targetless] 显式豁免。
var (
	// goalMinLen 是目标文本长度下限。80 个字符大约是一句能说清"打什么 + 什么算成功"
	// 的话；短于此的目标几乎必然缺一项。
	goalMinLen = 80

	goalTargetlessRE = regexp.MustCompile(`\[targetless\]`)
	goalURLRE        = regexp.MustCompile(`(?i)\bhttps?://\S+`)
	goalDomainRE     = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9-]{1,61}\.[a-z]{2,}(:[0-9]+)?(/\S*)?\b`)
	goalIPv4RE       = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}(:\d+)?\b`)
	goalLocalhostRE  = regexp.MustCompile(`(?i)\blocalhost:[0-9]+\b`)
	goalPathRE       = regexp.MustCompile(`(?i)(^|\s)/[a-z0-9_-]+(/[a-z0-9_.-]+)+`)
)

// goalGateCheck 在花掉第一个 token 之前校验任务目标是否可派活。
// 返回 nil 表示通过；否则返回给操作员看的错误（会以 400 回给前端）。
func goalGateCheck(goal string) error {
	g := strings.TrimSpace(goal)
	if goalTargetlessRE.MatchString(g) {
		return nil
	}
	if len(g) < goalMinLen {
		return errors.New("任务目标太短，不足以承载可验收的结果：请写清【打哪个目标】和【什么算成功】（至少 80 字符）；确实是无目标的纯材料分析任务，请显式写上 [targetless]")
	}
	if goalURLRE.MatchString(g) || goalDomainRE.MatchString(g) ||
		goalIPv4RE.MatchString(g) || goalLocalhostRE.MatchString(g) || goalPathRE.MatchString(g) {
		return nil
	}
	return errors.New("任务目标里没有出现任何目标对象：请补上要测试的 URL / 主机名 / IP / 路径（或对纯材料分析任务显式写上 [targetless]），否则 worker 可能被派去不相关的资产")
}
