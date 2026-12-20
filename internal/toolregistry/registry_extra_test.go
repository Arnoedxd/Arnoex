package toolregistry

import (
	"strings"
	"testing"
)

func TestStandardAttackToolsMetadata(t *testing.T) {
	seen := make(map[string]int)
	for i, spec := range StandardAttackTools {
		for field, value := range map[string]string{
			"Name":        spec.Name,
			"Category":    spec.Category,
			"Description": spec.Description,
			"RiskLevel":   spec.RiskLevel,
		} {
			if strings.TrimSpace(value) == "" {
				t.Errorf("StandardAttackTools[%d].%s is blank", i, field)
			}
		}
		if first, ok := seen[spec.Name]; ok {
			t.Errorf("StandardAttackTools[%d] and [%d] share name %q", first, i, spec.Name)
		} else {
			seen[spec.Name] = i
		}
	}
}
