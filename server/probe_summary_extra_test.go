package server

import "testing"

func TestProbeRiskSummaryHighSeverity(t *testing.T) {
	hit := probeRiskSummary(true, "high", []string{"r"})
	if got := hit["suggested_severity"]; got != "high" {
		t.Errorf("suggested_severity = %v, want high", got)
	}
}

func TestProbeRiskSummaryNoSignalDefaults(t *testing.T) {
	clean := probeRiskSummary(false, "", nil)
	if got := clean["suggested_severity"]; got != "info" {
		t.Errorf("suggested_severity = %v, want info", got)
	}
	if reasons, ok := clean["reasons"].([]string); !ok || reasons == nil || len(reasons) != 0 {
		t.Errorf("reasons = %#v, want non-nil empty []string", clean["reasons"])
	}
}

func TestProbeRiskSummaryNextAction(t *testing.T) {
	hit, _ := probeRiskSummary(true, "low", nil)["next_action"].(string)
	clean, _ := probeRiskSummary(false, "low", nil)["next_action"].(string)
	if hit == "" || clean == "" || hit == clean {
		t.Errorf("want distinct non-empty next_action values, got true=%q false=%q", hit, clean)
	}
}
