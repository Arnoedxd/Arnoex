package middleware

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRepoSkillsParse validates the tracked public skill packages with the
// same parser used by the runtime. Personal/local-only skills are intentionally
// absent from the public source tree and must not be required here.
func TestRepoSkillsParse(t *testing.T) {
	base := filepath.Join("..", "..", "..", "skills")
	if _, err := os.Stat(base); err != nil {
		t.Skipf("skills directory unavailable: %v", err)
	}
	entries, err := ScanSkillDir(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	byDir := map[string]bool{}
	for _, e := range entries {
		byDir[filepath.Base(e.Dir)] = true
	}
	want := []string{
		"scopesentry", "stealthcdp",
	}
	for _, name := range want {
		if !byDir[name] {
			t.Fatalf("restored skill %q was not parsed; entries=%d; have=%v", name, len(entries), byDir)
		}
	}
	if len(entries) < len(want) {
		t.Fatalf("expected at least %d parsed public skills, got %d", len(want), len(entries))
	}
}
