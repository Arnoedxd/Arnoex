package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/internal/auditverify"
)

// auditExportLedger returns the complete global audit ledger plus signed
// checkpoints in a self-verifying export document. Unlike the per-task export
// endpoint, this includes every event so an offline verifier can recompute the
// entire hash chain and checkpoint anchors.
func (s *Server) collectAuditExport(r *http.Request) (*auditverify.Export, int, error) {
	ctx := r.Context()
	events := make([]*db.AuditEvent, 0)
	after := int64(0)
	const pageSize = 1000
	const maxEvents = 100000
	for {
		page, err := s.m.pg.ListAuditEvents(ctx, 0, after, pageSize)
		if err != nil {
			return nil, 500, err
		}
		if len(page) == 0 {
			break
		}
		events = append(events, page...)
		after = page[len(page)-1].ID
		if len(events) >= maxEvents {
			return nil, 413, fmt.Errorf("audit ledger exceeds export limit; archive older events first")
		}
		if len(page) < pageSize {
			break
		}
	}
	checkpoints, err := s.allAuditCheckpoints(ctx, 10000)
	if err != nil {
		return nil, 500, err
	}
	exportedAt := time.Now().UTC().Format(time.RFC3339Nano)
	head := db.AuditGenesisHash
	lastID := int64(0)
	if len(events) > 0 {
		lastID = events[len(events)-1].ID
		head = events[len(events)-1].EventHash
	}
	return &auditverify.Export{
		Format:      auditverify.ExportFormat,
		ExportedAt:  exportedAt,
		Events:      events,
		Checkpoints: checkpoints,
		Manifest: auditverify.Manifest{
			SHA256:          auditverify.ManifestSHA256(auditverify.ExportFormat, exportedAt, events, checkpoints),
			EventCount:      int64(len(events)),
			LastEventID:     lastID,
			HeadHash:        head,
			CheckpointCount: len(checkpoints),
		},
	}, 0, nil
}

func (s *Server) auditExportLedger(w http.ResponseWriter, r *http.Request) {
	doc, code, err := s.collectAuditExport(r)
	if err != nil {
		writeErr(w, code, err.Error())
		return
	}
	writeJSON(w, 200, doc)
}

// auditExportZip packages the same verifiable ledger document with a short
// verifier README for offline handoff.
func (s *Server) auditExportZip(w http.ResponseWriter, r *http.Request) {
	doc, code, err := s.collectAuditExport(r)
	if err != nil {
		writeErr(w, code, err.Error())
		return
	}
	payload, err := json.Marshal(doc)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := []struct {
		name string
		data []byte
	}{
		{"audit-export.json", payload},
		{"README.txt", []byte(auditExportReadme)},
		{"verify.ps1", []byte(auditExportVerifyPS1)},
		{"verify.sh", []byte(auditExportVerifySH)},
	}
	var sums strings.Builder
	for _, file := range files {
		entry, err := zw.Create(file.name)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if _, err := entry.Write(file.data); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		sum := sha256.Sum256(file.data)
		sums.WriteString(hex.EncodeToString(sum[:]) + "  " + file.name + "\n")
	}
	sumFile, err := zw.Create("SHA256SUMS")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if _, err := sumFile.Write([]byte(sums.String())); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if err := zw.Close(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	filename := "arnoex-audit-ledger-" + time.Now().UTC().Format("20060102-150405") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

const auditExportReadme = `ARNOEX full audit ledger export

Contents:
  audit-export.json  full ledger document (format arnoex-audit-ledger-export/v1)
  verify.ps1         PowerShell wrapper for the offline verifier
  verify.sh          POSIX shell wrapper for the offline verifier
  SHA256SUMS         sha256 checksums for the four files above

Verify offline:
  1. unzip this archive inside the repository (or pass the repository root
     as the first argument to verify.ps1 / verify.sh)
  2. PowerShell:  .\verify.ps1 -RepoRoot . [-KeyFile audit.key]
     POSIX sh:    ./verify.sh . [audit.key]
     Direct:      go run ./cmd/arnoex-verify -input audit-export.json
     (checks manifest, complete event hash chain, checkpoint anchors/counts)
  3. optionally pass the audit.key path to also verify checkpoint signatures

Exit codes: 0 verified, 1 verification failed, 2 usage/IO/schema error.
Keep the audit.key outside the browsable workspace.
`

const auditExportVerifyPS1 = `param(
    [string]$RepoRoot = ".",
    [string]$KeyFile = ""
)
$ErrorActionPreference = "Stop"
$exportPath = Join-Path $PSScriptRoot "audit-export.json"
$sumsPath = Join-Path $PSScriptRoot "SHA256SUMS"
foreach ($line in Get-Content -LiteralPath $sumsPath) {
    if ($line -notmatch '^([0-9a-fA-F]{64})  (.+)$') { continue }
    $expected = $Matches[1].ToLowerInvariant()
    $name = $Matches[2]
    $path = Join-Path $PSScriptRoot $name
    $actual = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -ne $expected) {
        Write-Error "SHA256 mismatch: $name"
        exit 1
    }
    Write-Host "SHA256 OK: $name"
}
$goArgs = @("run", "./cmd/arnoex-verify", "-input", $exportPath)
if ($KeyFile -ne "") { $goArgs += @("-key-file", $KeyFile) }
Push-Location $RepoRoot
try { & go @goArgs } finally { Pop-Location }
exit $LASTEXITCODE
`

const auditExportVerifySH = `#!/usr/bin/env sh
set -eu
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=${1:-.}
KEY_FILE=${2:-}
if [ -f "$SCRIPT_DIR/SHA256SUMS" ]; then
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$SCRIPT_DIR" && sha256sum -c SHA256SUMS)
  elif command -v shasum >/dev/null 2>&1; then
    (cd "$SCRIPT_DIR" && shasum -a 256 -c SHA256SUMS)
  else
    echo "no sha256sum/shasum available for SHA256SUMS self-check" >&2
    exit 2
  fi
fi
cd "$REPO_ROOT"
if [ -n "$KEY_FILE" ]; then
  exec go run ./cmd/arnoex-verify -input "$SCRIPT_DIR/audit-export.json" -key-file "$KEY_FILE"
else
  exec go run ./cmd/arnoex-verify -input "$SCRIPT_DIR/audit-export.json"
fi
`
