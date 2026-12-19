package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDebugConnsIncludesRuntimeAndSkillCatalog(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ dir, name, desc string }{
		{"skill-a", "skill-a", "first diagnostic skill"},
		{"skill-b", "skill-b", "第二个诊断技能"},
	} {
		if err := os.MkdirAll(filepath.Join(dir, tc.dir), 0o755); err != nil {
			t.Fatal(err)
		}
		md := "---\nname: " + tc.name + "\ndescription: " + tc.desc + "\n---\nbody"
		if err := os.WriteFile(filepath.Join(dir, tc.dir, "SKILL.md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s := &Server{skillDir: dir}
	rec := httptest.NewRecorder()
	s.debugConns(rec, httptest.NewRequest(http.MethodGet, "/api/debug/conns", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v body=%s", err, rec.Body.String())
	}
	for _, key := range []string{"sse", "inflight", "goroutines", "runtime", "skills"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("diagnostic response missing %q: %v", key, body)
		}
	}
	rt, ok := body["runtime"].(map[string]any)
	if !ok || rt["go_version"] == "" {
		t.Fatalf("runtime diagnostics malformed: %#v", body["runtime"])
	}
	if _, ok := rt["heap_alloc_bytes"].(float64); !ok {
		t.Fatalf("heap_alloc_bytes missing: %#v", rt)
	}
	skills, ok := body["skills"].(map[string]any)
	if !ok || skills["entries"].(float64) != 2 {
		t.Fatalf("skills diagnostic entries=%v want 2", body["skills"])
	}
	if got := skills["description_chars"].(float64); got < 20 {
		t.Fatalf("skills description_chars=%v, want combined rune length", got)
	}
}
