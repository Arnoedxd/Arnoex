package server

import "testing"

func TestProbeRiskSummaryShape(t *testing.T) {
	hit := probeRiskSummary(true, "", []string{"reason_a"})
	if hit["signal"] != true || hit["suggested_severity"] != "medium" || hit["manual_review_required"] != true {
		t.Fatalf("hit summary = %+v", hit)
	}
	if reasons, ok := hit["reasons"].([]string); !ok || len(reasons) != 1 || reasons[0] != "reason_a" {
		t.Fatalf("hit reasons = %#v", hit["reasons"])
	}
	clean := probeRiskSummary(false, "low", nil)
	if clean["signal"] != false || clean["suggested_severity"] != "low" {
		t.Fatalf("clean summary = %+v", clean)
	}
	if reasons, ok := clean["reasons"].([]string); !ok || len(reasons) != 0 {
		t.Fatalf("clean reasons = %#v", clean["reasons"])
	}
}
