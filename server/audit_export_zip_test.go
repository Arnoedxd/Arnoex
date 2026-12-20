package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Arnoedxd/Arnoex/internal/auditverify"
)

func TestAuditLedgerZipExportIsVerifiable(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	key := []byte("0123456789abcdef0123456789abcdef")
	s.auditKey = key
	createRec := httptest.NewRecorder()
	s.auditCreateCheckpoint(createRec, httptest.NewRequest("POST", "/api/audit/checkpoint", nil))
	if createRec.Code != 200 {
		t.Fatalf("create checkpoint status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	rec := httptest.NewRecorder()
	s.auditExportZip(rec, httptest.NewRequest("GET", "/api/audit/export.zip", nil))
	if rec.Code != 200 {
		t.Fatalf("zip export status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content-type=%q", ct)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("zip.OpenReader: %v", err)
	}
	var exportBytes, readme, ps1, sh, sums []byte
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		switch f.Name {
		case "audit-export.json":
			exportBytes = data
		case "README.txt":
			readme = data
		case "verify.ps1":
			ps1 = data
		case "verify.sh":
			sh = data
		case "SHA256SUMS":
			sums = data
		}
	}
	if len(exportBytes) == 0 || !strings.Contains(string(readme), "arnoex-verify") {
		t.Fatalf("zip entries missing: export=%d readme=%q", len(exportBytes), string(readme))
	}
	if !strings.Contains(string(ps1), "arnoex-verify") || !strings.Contains(string(sh), "arnoex-verify") ||
		!strings.Contains(string(ps1), "SHA256SUMS") || !strings.Contains(string(sh), "SHA256SUMS") {
		t.Fatalf("verify scripts missing: ps1=%q sh=%q", string(ps1), string(sh))
	}
	sumLine := hex.EncodeToString(func() []byte { s := sha256.Sum256(exportBytes); return s[:] }()) + "  audit-export.json"
	if !strings.Contains(string(sums), sumLine) {
		t.Fatalf("SHA256SUMS missing export hash: %q want %q", string(sums), sumLine)
	}
	report, err := auditverify.Verify(exportBytes, key)
	if err != nil || !report.Verified || !report.SignaturesVerified || report.CheckpointsChecked != 1 {
		t.Fatalf("zip export verify = %+v err=%v", report, err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(exportBytes, &decoded); err != nil || decoded["format"] != auditverify.ExportFormat {
		t.Fatalf("decoded export format = %v err=%v", decoded["format"], err)
	}
}
