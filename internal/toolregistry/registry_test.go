package toolregistry

import "testing"

func TestStandardAttackToolsMetadataComplete(t *testing.T) {
	if len(StandardAttackTools) == 0 {
		t.Fatal("no standard attack tools registered")
	}
	seen := map[string]bool{}
	allowedRisk := map[string]bool{"low": true, "medium": true, "high": true, "critical": true}
	for _, spec := range StandardAttackTools {
		if spec.Name == "" || spec.Domain != "external" || spec.RequiredMode != "pentest" || spec.Description == "" || spec.Category == "" {
			t.Fatalf("incomplete spec: %+v", spec)
		}
		if !allowedRisk[spec.RiskLevel] {
			t.Fatalf("invalid risk_level for %s: %q", spec.Name, spec.RiskLevel)
		}
		if !spec.DefaultEnabled {
			t.Fatalf("%s should be enabled by default", spec.Name)
		}
		if seen[spec.Name] {
			t.Fatalf("duplicate tool %q", spec.Name)
		}
		seen[spec.Name] = true
	}
}
