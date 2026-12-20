package tools

import (
	"strings"
	"testing"
)

func TestSanitizeInheritedEnv(t *testing.T) {
	env := []string{
		"PATH=/usr/bin",
		"HOME=/tmp/home",
		"SAFE_SETTING=1",
		"DSH_SESSION=x",
		"ARNOEX_DB_PATH=/secret/db",
		"OPENAI_API_KEY=secret1",
		"ANTHROPIC_API_KEY=secret2",
		"AWS_SECRET_ACCESS_KEY=secret3",
		"GITHUB_TOKEN=secret4",
		"MY_CUSTOM_SECRET=secret5",
		"MY_SERVICE_PASSWORD=secret6",
	}
	got := SanitizeInheritedEnv(env)
	joined := strings.Join(got, "\n")
	for _, want := range []string{"PATH=/usr/bin", "HOME=/tmp/home", "SAFE_SETTING=1"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("safe env %q was removed: %v", want, got)
		}
	}
	for _, forbidden := range []string{"DSH_SESSION", "ARNOEX_DB_PATH", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "AWS_SECRET_ACCESS_KEY", "GITHUB_TOKEN", "MY_CUSTOM_SECRET", "MY_SERVICE_PASSWORD"} {
		if strings.Contains(joined, forbidden+"=") {
			t.Fatalf("sensitive env %q leaked: %v", forbidden, got)
		}
	}
	// Explicit per-run overrides are merged after sanitizing and must survive.
	merged := mergeEnv(got, []string{"OPENAI_API_KEY=explicit-task-key", "SAFE_SETTING=2"})
	joined = strings.Join(merged, "\n")
	if !strings.Contains(joined, "OPENAI_API_KEY=explicit-task-key") || !strings.Contains(joined, "SAFE_SETTING=2") {
		t.Fatalf("explicit overrides were not preserved: %v", merged)
	}
}
