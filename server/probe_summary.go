package server

// probeRiskSummary gives every standard external probe a common result summary
// shape. It is advisory only; tools still return their detailed raw evidence.
func probeRiskSummary(signal bool, suggestedSeverity string, reasons []string) map[string]any {
	if suggestedSeverity == "" {
		suggestedSeverity = "info"
	}
	if signal && suggestedSeverity == "info" {
		suggestedSeverity = "medium"
	}
	if reasons == nil {
		reasons = []string{}
	}
	nextAction := "收集基线并人工复核后继续验证"
	if signal {
		nextAction = "按 reasons 定位候选点，使用最小化请求复核并记录证据"
	}
	return map[string]any{
		"signal":                 signal,
		"suggested_severity":     suggestedSeverity,
		"reasons":                reasons,
		"manual_review_required": true,
		"next_action":            nextAction,
	}
}
