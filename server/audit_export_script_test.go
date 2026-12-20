package server

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAuditExportPowerShellScriptExecution(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("PowerShell wrapper test is Windows-specific")
	}
	shell, err := exec.LookPath("pwsh")
	if err != nil {
		shell, err = exec.LookPath("powershell.exe")
		if err != nil {
			t.Skip("PowerShell not available")
		}
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not available")
	}
	s, _ := newTraceabilityExtraServer(t)
	s.auditKey = []byte("0123456789abcdef0123456789abcdef")
	createRec := httptest.NewRecorder()
	s.auditCreateCheckpoint(createRec, httptest.NewRequest("POST", "/api/audit/checkpoint", nil))
	if createRec.Code != 200 {
		t.Fatalf("create checkpoint status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	zipRec := httptest.NewRecorder()
	s.auditExportZip(zipRec, httptest.NewRequest("GET", "/api/audit/export.zip", nil))
	if zipRec.Code != 200 {
		t.Fatalf("zip export status=%d body=%s", zipRec.Code, zipRec.Body.String())
	}
	dir := t.TempDir()
	zr, err := zip.NewReader(bytes.NewReader(zipRec.Body.Bytes()), int64(zipRec.Body.Len()))
	if err != nil {
		t.Fatalf("open export zip: %v", err)
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, f.Name), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", f.Name, err)
		}
	}
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	keyPath := filepath.Join(dir, "audit.key")
	if err := os.WriteFile(keyPath, s.auditKey, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	cmd := exec.Command(shell, "-NoProfile", "-ExecutionPolicy", "Bypass",
		"-File", filepath.Join(dir, "verify.ps1"), "-RepoRoot", repoRoot, "-KeyFile", keyPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("verify.ps1 failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "SHA256 OK: audit-export.json") || !strings.Contains(string(out), `"verified": true`) {
		t.Fatalf("verify.ps1 output missing expected result:\n%s", string(out))
	}
}

func TestAuditExportShellScriptExecution(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not available")
	}
	s, _ := newTraceabilityExtraServer(t)
	s.auditKey = []byte("0123456789abcdef0123456789abcdef")
	createRec := httptest.NewRecorder()
	s.auditCreateCheckpoint(createRec, httptest.NewRequest("POST", "/api/audit/checkpoint", nil))
	if createRec.Code != 200 {
		t.Fatalf("create checkpoint status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	zipRec := httptest.NewRecorder()
	s.auditExportZip(zipRec, httptest.NewRequest("GET", "/api/audit/export.zip", nil))
	if zipRec.Code != 200 {
		t.Fatalf("zip export status=%d body=%s", zipRec.Code, zipRec.Body.String())
	}
	dir := t.TempDir()
	zr, err := zip.NewReader(bytes.NewReader(zipRec.Body.Bytes()), int64(zipRec.Body.Len()))
	if err != nil {
		t.Fatalf("open export zip: %v", err)
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, f.Name), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", f.Name, err)
		}
	}
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	keyPath := filepath.Join(dir, "audit.key")
	if err := os.WriteFile(keyPath, s.auditKey, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	cmd := exec.Command(shell, filepath.Join(dir, "verify.sh"), repoRoot, keyPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("verify.sh failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "audit-export.json: OK") || !strings.Contains(string(out), `"verified": true`) {
		t.Fatalf("verify.sh output missing expected result:\n%s", string(out))
	}
}
