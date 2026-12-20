package auditverify

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func testEvent(t *testing.T, prev string, id int64, payload string) *db.AuditEvent {
	t.Helper()
	sum := sha256.Sum256([]byte(payload))
	e := &db.AuditEvent{
		ID: id, Timestamp: "2026-12-20T00:00:00Z", TaskID: 1, TaskMode: "pentest",
		EventType: "task.created", Actor: "test", Payload: json.RawMessage(payload),
		PayloadSHA256: hex.EncodeToString(sum[:]), PrevHash: prev,
	}
	e.EventHash = db.AuditEventHash(prev, e)
	return e
}

func TestVerifyManifestChainAndSignatures(t *testing.T) {
	events := make([]*db.AuditEvent, 0, 2)
	e1 := testEvent(t, db.AuditGenesisHash, 1, `{"step":1}`)
	e2 := testEvent(t, e1.EventHash, 2, `{"step":2}`)
	events = append(events, e1, e2)
	key := []byte("0123456789abcdef0123456789abcdef")
	sum := sha256.Sum256(key)
	keyID := hex.EncodeToString(sum[:8])
	cp := &db.AuditCheckpoint{ID: 1, Timestamp: "2026-12-20T00:01:00Z", LastEventID: 2, EventCount: 2, HeadHash: e2.EventHash, KeyID: keyID, Version: 1}
	mac := hmac.New(sha256.New, key)
	mac.Write(checkpointMessage(cp))
	cp.Signature = hex.EncodeToString(mac.Sum(nil))
	checkpoints := []*db.AuditCheckpoint{cp}
	exportedAt := "2026-12-20T00:02:00Z"
	doc := Export{
		Format: ExportFormat, ExportedAt: exportedAt, Events: events, Checkpoints: checkpoints,
		Manifest: Manifest{
			SHA256:     ManifestSHA256(ExportFormat, exportedAt, events, checkpoints),
			EventCount: 2, LastEventID: 2, HeadHash: e2.EventHash, CheckpointCount: 1,
		},
	}
	raw, _ := json.Marshal(doc)
	report, err := Verify(raw, key)
	if err != nil || !report.Verified || !report.ManifestOK || !report.SignaturesVerified || report.EventsChecked != 2 || report.CheckpointsChecked != 1 {
		t.Fatalf("report = %+v err=%v", report, err)
	}
	if _, err := Verify(raw, nil); err != nil {
		t.Fatalf("verify without key: %v", err)
	}
	pretty, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("marshal pretty: %v", err)
	}
	prettyReport, err := Verify(pretty, key)
	if err != nil || !prettyReport.Verified || !prettyReport.SignaturesVerified {
		t.Fatalf("pretty export report = %+v err=%v", prettyReport, err)
	}
	// Tamper event payload: manifest still covers events, so hash check or
	// manifest check must fail.
	events[0].Payload = json.RawMessage(`{"step":9}`)
	bad, _ := json.Marshal(Export{Format: doc.Format, ExportedAt: doc.ExportedAt, Events: events, Checkpoints: checkpoints, Manifest: doc.Manifest})
	report, err = Verify(bad, key)
	if err != nil || report.Verified {
		t.Fatalf("tampered report = %+v err=%v", report, err)
	}
	// Tamper signature on a fresh valid document.
	cp.Signature = "deadbeef"
	f1 := testEvent(t, db.AuditGenesisHash, 1, `{"step":1}`)
	f2 := testEvent(t, f1.EventHash, 2, `{"step":2}`)
	fresh := []*db.AuditEvent{f1, f2}
	badSig, _ := json.Marshal(Export{Format: doc.Format, ExportedAt: doc.ExportedAt, Events: fresh, Checkpoints: checkpoints, Manifest: Manifest{
		SHA256:     ManifestSHA256(ExportFormat, doc.ExportedAt, fresh, checkpoints),
		EventCount: 2, LastEventID: 2, HeadHash: f2.EventHash, CheckpointCount: 1,
	}})
	report, err = Verify(badSig, key)
	if err != nil || report.Verified || report.Reason != "checkpoint signature mismatch" {
		t.Fatalf("bad signature report = %+v err=%v", report, err)
	}
	// Build a minimal valid zip and prove VerifyZip checks SHA256SUMS + export.
	zipEvents := []*db.AuditEvent{f1, f2}
	zipCP := &db.AuditCheckpoint{ID: 1, Timestamp: cp.Timestamp, LastEventID: 2, EventCount: 2, HeadHash: f2.EventHash, KeyID: keyID, Version: 1}
	zipMac := hmac.New(sha256.New, key)
	zipMac.Write(checkpointMessage(zipCP))
	zipCP.Signature = hex.EncodeToString(zipMac.Sum(nil))
	zipCheckpoints := []*db.AuditCheckpoint{zipCP}
	zipDoc := Export{
		Format: ExportFormat, ExportedAt: exportedAt, Events: zipEvents, Checkpoints: zipCheckpoints,
		Manifest: Manifest{
			SHA256:     ManifestSHA256(ExportFormat, exportedAt, zipEvents, zipCheckpoints),
			EventCount: 2, LastEventID: 2, HeadHash: f2.EventHash, CheckpointCount: 1,
		},
	}
	exportBytes, _ := json.Marshal(zipDoc)
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	add := func(name string, data []byte) {
		w, _ := zw.Create(name)
		_, _ = w.Write(data)
	}
	add("audit-export.json", exportBytes)
	exportSum := sha256.Sum256(exportBytes)
	add("SHA256SUMS", []byte(hex.EncodeToString(exportSum[:])+"  audit-export.json\n"))
	_ = zw.Close()
	zr, err := VerifyZip(zbuf.Bytes(), key)
	if err != nil || !zr.Verified || !zr.ZipChecksumsOK || !zr.SignaturesVerified {
		t.Fatalf("zip verify = %+v err=%v", zr, err)
	}
	// Tamper the archived export while keeping the original SHA256SUMS;
	// checksum enforcement must reject the archive.
	tampered := bytes.Replace(exportBytes, []byte(`"step":1`), []byte(`"step":9`), 1)
	var badBuf bytes.Buffer
	badZW := zip.NewWriter(&badBuf)
	badExport, _ := badZW.Create("audit-export.json")
	_, _ = badExport.Write(tampered)
	badSums, _ := badZW.Create("SHA256SUMS")
	_, _ = badSums.Write([]byte(hex.EncodeToString(exportSum[:]) + "  audit-export.json\n"))
	_ = badZW.Close()
	zr2, _ := VerifyZip(badBuf.Bytes(), key)
	if zr2 == nil || zr2.Verified || zr2.ZipChecksumsOK {
		t.Fatalf("tampered zip unexpectedly verified: %+v", zr2)
	}
	// Extra files not listed in SHA256SUMS must also be rejected.
	var extraBuf bytes.Buffer
	extraZW := zip.NewWriter(&extraBuf)
	extraExport, _ := extraZW.Create("audit-export.json")
	_, _ = extraExport.Write(exportBytes)
	extraSums, _ := extraZW.Create("SHA256SUMS")
	_, _ = extraSums.Write([]byte(hex.EncodeToString(exportSum[:]) + "  audit-export.json\n"))
	extraFile, _ := extraZW.Create("unlisted.txt")
	_, _ = extraFile.Write([]byte("not covered"))
	_ = extraZW.Close()
	zr3, _ := VerifyZip(extraBuf.Bytes(), key)
	if zr3 == nil || zr3.Verified || zr3.Reason != "SHA256SUMS missing entry: unlisted.txt" {
		t.Fatalf("unlisted zip file report = %+v", zr3)
	}
}
