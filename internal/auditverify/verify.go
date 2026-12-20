// Package auditverify independently verifies ARNOEX audit ledger export
// bundles without importing server code. It can be used by the arnoex-verify
// CLI or by tests.
package auditverify

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Arnoedxd/Arnoex/db"
)

const ExportFormat = "arnoex-audit-ledger-export/v1"

type Manifest struct {
	SHA256          string `json:"sha256"`
	EventCount      int64  `json:"event_count"`
	LastEventID     int64  `json:"last_event_id"`
	HeadHash        string `json:"head_hash"`
	CheckpointCount int    `json:"checkpoint_count"`
}

// Export is the full-ledger export document served by GET /api/audit/export.
type Export struct {
	Format      string                `json:"format"`
	ExportedAt  string                `json:"exported_at"`
	Events      []*db.AuditEvent      `json:"events"`
	Checkpoints []*db.AuditCheckpoint `json:"checkpoints"`
	Manifest    Manifest              `json:"manifest"`
}

type exportBody struct {
	Format      string                `json:"format"`
	ExportedAt  string                `json:"exported_at"`
	Events      []*db.AuditEvent      `json:"events"`
	Checkpoints []*db.AuditCheckpoint `json:"checkpoints"`
}

// CanonicalBytes returns the canonical JSON covered by Manifest.SHA256.
func CanonicalBytes(format, exportedAt string, events []*db.AuditEvent, checkpoints []*db.AuditCheckpoint) []byte {
	if events == nil {
		events = []*db.AuditEvent{}
	}
	if checkpoints == nil {
		checkpoints = []*db.AuditCheckpoint{}
	}
	normalized := make([]*db.AuditEvent, 0, len(events))
	for _, e := range events {
		if e == nil {
			normalized = append(normalized, nil)
			continue
		}
		copyEvent := *e
		copyEvent.Payload = canonicalPayload(e.Payload)
		normalized = append(normalized, &copyEvent)
	}
	b, _ := json.Marshal(exportBody{Format: format, ExportedAt: exportedAt, Events: normalized, Checkpoints: checkpoints})
	return b
}

func canonicalPayload(raw []byte) []byte {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return raw
	}
	return compact.Bytes()
}

func ManifestSHA256(format, exportedAt string, events []*db.AuditEvent, checkpoints []*db.AuditCheckpoint) string {
	sum := sha256.Sum256(CanonicalBytes(format, exportedAt, events, checkpoints))
	return hex.EncodeToString(sum[:])
}

type Report struct {
	Verified              bool   `json:"verified"`
	ManifestOK            bool   `json:"manifest_ok"`
	EventsChecked         int    `json:"events_checked"`
	ChainHead             string `json:"chain_head,omitempty"`
	CheckpointsChecked    int    `json:"checkpoints_checked"`
	SignaturesVerified    bool   `json:"signatures_verified"`
	SignatureCheckSkipped bool   `json:"signature_check_skipped"`
	BrokenEventID         int64  `json:"broken_event_id,omitempty"`
	BrokenCheckpointID    int64  `json:"broken_checkpoint_id,omitempty"`
	Reason                string `json:"reason,omitempty"`
	ZipChecksumsOK        bool   `json:"zip_checksums_ok,omitempty"`
}

// VerifyZip validates an audit-export.zip archive: SHA256SUMS entries (when
// present) must cover and match every listed file, then audit-export.json is
// verified with the same manifest/chain/checkpoint logic as Verify.
func VerifyZip(zipData []byte, auditKey []byte) (*Report, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("open zip entry %s: %w", f.Name, err)
		}
		data, rerr := io.ReadAll(rc)
		_ = rc.Close()
		if rerr != nil {
			return nil, fmt.Errorf("read zip entry %s: %w", f.Name, rerr)
		}
		files[f.Name] = data
	}
	report := &Report{}
	if sums, ok := files["SHA256SUMS"]; ok {
		checked := 0
		listed := map[string]bool{}
		for _, line := range strings.Split(string(sums), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.Fields(line)
			if len(parts) != 2 || len(parts[0]) != 64 {
				report.Verified = false
				report.Reason = "invalid SHA256SUMS line"
				return report, nil
			}
			data, exists := files[parts[1]]
			if !exists {
				report.Verified = false
				report.Reason = "SHA256SUMS references missing file: " + parts[1]
				return report, nil
			}
			listed[parts[1]] = true
			sum := sha256.Sum256(data)
			if !strings.EqualFold(hex.EncodeToString(sum[:]), parts[0]) {
				report.Verified = false
				report.Reason = "zip sha256 mismatch: " + parts[1]
				return report, nil
			}
			checked++
		}
		if checked > 0 {
			report.ZipChecksumsOK = true
		}
		for name := range files {
			if name == "SHA256SUMS" {
				continue
			}
			if !listed[name] {
				report.ZipChecksumsOK = false
				report.Verified = false
				report.Reason = "SHA256SUMS missing entry: " + name
				return report, nil
			}
		}
	} else {
		report.Verified = false
		report.Reason = "SHA256SUMS missing"
		return report, nil
	}
	export, ok := files["audit-export.json"]
	if !ok {
		report.Verified = false
		report.Reason = "audit-export.json missing"
		return report, nil
	}
	inner, err := Verify(export, auditKey)
	if err != nil {
		return nil, err
	}
	inner.ZipChecksumsOK = report.ZipChecksumsOK
	return inner, nil
}

func auditKeyID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:8])
}

func checkpointMessage(cp *db.AuditCheckpoint) []byte {
	return []byte(fmt.Sprintf("arnoex-audit-checkpoint-v%d\n%d\n%d\n%s\n%s\n%s",
		cp.Version, cp.LastEventID, cp.EventCount, cp.HeadHash, cp.KeyID, cp.Timestamp))
}

func signCheckpoint(key []byte, cp *db.AuditCheckpoint) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(checkpointMessage(cp))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify validates the manifest digest, the complete event hash chain and
// (when auditKey is non-empty) every checkpoint HMAC and anchor.
func Verify(data []byte, auditKey []byte) (*Report, error) {
	var doc Export
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("decode export: %w", err)
	}
	if doc.Format != ExportFormat {
		return nil, fmt.Errorf("unsupported export format %q", doc.Format)
	}
	report := &Report{}
	fail := func(reason string) (*Report, error) {
		report.Verified = false
		report.Reason = reason
		return report, nil
	}
	wantDigest := ManifestSHA256(doc.Format, doc.ExportedAt, doc.Events, doc.Checkpoints)
	if subtle.ConstantTimeCompare([]byte(wantDigest), []byte(doc.Manifest.SHA256)) != 1 {
		return fail("manifest sha256 mismatch")
	}
	report.ManifestOK = true

	prev := db.AuditGenesisHash
	byID := make(map[int64]*db.AuditEvent, len(doc.Events))
	countUpTo := map[int64]int64{}
	var count int64
	for _, e := range doc.Events {
		count++
		if e == nil {
			report.BrokenEventID = count
			return fail("nil audit event")
		}
		sum := sha256.Sum256(canonicalPayload(e.Payload))
		if hex.EncodeToString(sum[:]) != e.PayloadSHA256 {
			report.BrokenEventID = e.ID
			return fail("payload_sha256 mismatch")
		}
		if e.PrevHash != prev {
			report.BrokenEventID = e.ID
			return fail("prev_hash mismatch")
		}
		if got := db.AuditEventHash(prev, e); got != e.EventHash {
			report.BrokenEventID = e.ID
			return fail("event_hash mismatch")
		}
		prev = e.EventHash
		report.EventsChecked++
		byID[e.ID] = e
		countUpTo[e.ID] = count
	}
	report.ChainHead = prev
	if doc.Manifest.EventCount != count || doc.Manifest.LastEventID != lastEventID(doc.Events) || doc.Manifest.HeadHash != prev {
		return fail("manifest chain summary mismatch")
	}
	report.CheckpointsChecked = len(doc.Checkpoints)
	if doc.Manifest.CheckpointCount != len(doc.Checkpoints) {
		return fail("manifest checkpoint count mismatch")
	}
	report.SignatureCheckSkipped = len(auditKey) == 0
	report.SignaturesVerified = len(auditKey) > 0
	keyID := auditKeyID(auditKey)
	for _, cp := range doc.Checkpoints {
		if cp == nil {
			return fail("nil checkpoint")
		}
		report.BrokenCheckpointID = cp.ID
		if len(auditKey) > 0 {
			if cp.KeyID != keyID {
				return fail("checkpoint key_id mismatch")
			}
			if subtle.ConstantTimeCompare([]byte(signCheckpoint(auditKey, cp)), []byte(cp.Signature)) != 1 {
				return fail("checkpoint signature mismatch")
			}
		}
		event, ok := byID[cp.LastEventID]
		if !ok || event.EventHash != cp.HeadHash {
			return fail("checkpoint event anchor mismatch")
		}
		if countUpTo[cp.LastEventID] != cp.EventCount {
			return fail("checkpoint event_count mismatch")
		}
	}
	report.BrokenCheckpointID = 0
	report.Verified = true
	return report, nil
}

func lastEventID(events []*db.AuditEvent) int64 {
	if len(events) == 0 {
		return 0
	}
	return events[len(events)-1].ID
}
