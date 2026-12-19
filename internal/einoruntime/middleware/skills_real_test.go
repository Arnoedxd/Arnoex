package middleware

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRepoSkillsParse validates the shipped/restored skill packages with the
// same parser used by the runtime. It is skipped in checkouts that do not carry
// the skills directory alongside the Go module (for example tiny unit fixtures).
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
		"exploit-sqli", "exploit-xss", "exploit-lfi", "exploit-file-download",
		"route-guard-bypass", "sensitive-info-leak", "src-hunting",
		"web-feature-search", "sqlmap-sqli", "api-recon",
		"bug-bounty-report-writer", "security_reporter",
	}
	for _, name := range want {
		if !byDir[name] {
			t.Fatalf("restored skill %q was not parsed; entries=%d; have=%v", name, len(entries), byDir)
		}
	}
	if len(entries) < 20 {
		t.Fatalf("expected at least 20 parsed skills, got %d", len(entries))
	}
}
