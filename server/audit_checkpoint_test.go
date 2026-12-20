package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
	"github.com/Arnoedxd/Arnoex/internal/auditverify"
)

func setAuditTestKey(s *Server) {
	if len(s.auditKey) == 0 {
		s.auditKey = []byte("0123456789abcdef0123456789abcdef")
	}
}

func TestAuditCheckpointCreateListAndVerify(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	setAuditTestKey(s)
	createRec := httptest.NewRecorder()
	s.auditCreateCheckpoint(createRec, httptest.NewRequest("POST", "/api/audit/checkpoint", nil))
	if createRec.Code != 200 {
		t.Fatalf("create checkpoint status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Created    bool               `json:"created"`
		Checkpoint db.AuditCheckpoint `json:"checkpoint"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode checkpoint: %v", err)
	}
	if !created.Created || created.Checkpoint.ID <= 0 || created.Checkpoint.EventCount < 1 || len(created.Checkpoint.Signature) != 64 {
		t.Fatalf("checkpoint = %+v", created)
	}
	listRec := httptest.NewRecorder()
	s.auditListCheckpoints(listRec, httptest.NewRequest("GET", "/api/audit/checkpoints", nil))
	if listRec.Code != 200 {
		t.Fatalf("list status=%d", listRec.Code)
	}
	var listed struct {
		Count       int                  `json:"count"`
		Checkpoints []db.AuditCheckpoint `json:"checkpoints"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil || listed.Count != 1 || len(listed.Checkpoints) != 1 {
		t.Fatalf("listed = %+v err=%v", listed, err)
	}
	verifyRec := httptest.NewRecorder()
	s.auditVerifyCheckpoints(verifyRec, httptest.NewRequest("POST", "/api/audit/checkpoints/verify", nil))
	if verifyRec.Code != 200 {
		t.Fatalf("verify status=%d body=%s", verifyRec.Code, verifyRec.Body.String())
	}
	var verified struct {
		Verified    bool   `json:"verified"`
		Checkpoints int    `json:"checkpoints"`
		Reason      string `json:"reason"`
	}
	if err := json.Unmarshal(verifyRec.Body.Bytes(), &verified); err != nil || !verified.Verified || verified.Checkpoints != 1 {
		t.Fatalf("verified = %+v err=%v", verified, err)
	}
	globalEvents, err := s.m.pg.ListAuditEvents(t.Context(), 0, 0, 100)
	if err != nil {
		t.Fatalf("list global audit events: %v", err)
	}
	checkpointVerifiedLogged := false
	for _, e := range globalEvents {
		if e.EventType == "audit.checkpoints.verified" && e.Status == "ok" {
			checkpointVerifiedLogged = true
		}
	}
	if !checkpointVerifiedLogged {
		t.Fatal("audit.checkpoints.verified event was not logged")
	}
	chainRec := httptest.NewRecorder()
	s.auditVerifyChain(chainRec, httptest.NewRequest("POST", "/api/audit/verify", nil))
	if chainRec.Code != 200 {
		t.Fatalf("verify chain status=%d", chainRec.Code)
	}
	globalEvents, err = s.m.pg.ListAuditEvents(t.Context(), 0, 0, 100)
	if err != nil {
		t.Fatalf("list global events after chain verify: %v", err)
	}
	chainVerifiedLogged := false
	for _, e := range globalEvents {
		if e.EventType == "audit.chain.verified" && e.Status == "ok" {
			chainVerifiedLogged = true
		}
	}
	if !chainVerifiedLogged {
		t.Fatal("audit.chain.verified event was not logged")
	}
	// Tamper the stored signature: verification must fail explicitly.
	if _, err := s.m.pg.Exec(`UPDATE audit_checkpoints SET signature=$1 WHERE id=$2`, "deadbeef", created.Checkpoint.ID); err != nil {
		t.Fatalf("tamper checkpoint: %v", err)
	}
	verifyRec2 := httptest.NewRecorder()
	s.auditVerifyCheckpoints(verifyRec2, httptest.NewRequest("POST", "/api/audit/checkpoints/verify", nil))
	if verifyRec2.Code != 200 {
		t.Fatalf("verify2 status=%d", verifyRec2.Code)
	}
	if err := json.Unmarshal(verifyRec2.Body.Bytes(), &verified); err != nil || verified.Verified || verified.Reason != "signature mismatch" {
		t.Fatalf("tampered verification = %+v err=%v", verified, err)
	}
}

func TestAuditSigningKeyPersists(t *testing.T) {
	dir := t.TempDir()
	key1, err := loadOrCreateAuditKey(dir, dir)
	if err != nil || len(key1) < 32 {
		t.Fatalf("first key len=%d err=%v", len(key1), err)
	}
	key2, err := loadOrCreateAuditKey(dir, dir)
	if err != nil || string(key1) != string(key2) {
		t.Fatalf("key did not persist: err=%v", err)
	}
}

func TestAuditLedgerExportVerifiesIndependently(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	key := []byte("0123456789abcdef0123456789abcdef")
	s.auditKey = key
	createRec := httptest.NewRecorder()
	s.auditCreateCheckpoint(createRec, httptest.NewRequest("POST", "/api/audit/checkpoint", nil))
	if createRec.Code != 200 {
		t.Fatalf("create checkpoint status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	exportRec := httptest.NewRecorder()
	s.auditExportLedger(exportRec, httptest.NewRequest("GET", "/api/audit/export", nil))
	if exportRec.Code != 200 {
		t.Fatalf("export status=%d body=%s", exportRec.Code, exportRec.Body.String())
	}
	report, err := auditverify.Verify(exportRec.Body.Bytes(), key)
	if err != nil || !report.Verified || !report.SignaturesVerified || !report.ManifestOK || report.EventsChecked < 2 || report.CheckpointsChecked != 1 {
		t.Fatalf("independent verify = %+v err=%v", report, err)
	}
}

func TestAuditCheckpointListPagination(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	setAuditTestKey(s)
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		s.auditCreateCheckpoint(rec, httptest.NewRequest("POST", "/api/audit/checkpoint", nil))
		if rec.Code != 200 {
			t.Fatalf("create checkpoint %d status=%d body=%s", i, rec.Code, rec.Body.String())
		}
	}
	firstReq := httptest.NewRequest("GET", "/api/audit/checkpoints?limit=1", nil)
	firstRec := httptest.NewRecorder()
	s.auditListCheckpoints(firstRec, firstReq)
	var first struct {
		Count       int                  `json:"count"`
		Checkpoints []db.AuditCheckpoint `json:"checkpoints"`
		NextAfter   int64                `json:"next_after"`
	}
	if err := json.Unmarshal(firstRec.Body.Bytes(), &first); err != nil || first.Count != 1 || len(first.Checkpoints) != 1 {
		t.Fatalf("first page = %+v err=%v", first, err)
	}
	secondReq := httptest.NewRequest("GET", "/api/audit/checkpoints?limit=1&after="+strconv.FormatInt(first.NextAfter, 10), nil)
	secondRec := httptest.NewRecorder()
	s.auditListCheckpoints(secondRec, secondReq)
	var second struct {
		Count       int                  `json:"count"`
		Checkpoints []db.AuditCheckpoint `json:"checkpoints"`
		AfterID     int64                `json:"after_id"`
	}
	if err := json.Unmarshal(secondRec.Body.Bytes(), &second); err != nil || second.Count != 1 || second.AfterID != first.NextAfter || second.Checkpoints[0].ID <= first.Checkpoints[0].ID {
		t.Fatalf("second page = %+v err=%v", second, err)
	}
	rangeReq := httptest.NewRequest("GET", "/api/audit/checkpoints?since=2000-01-01T00:00:00Z&until=2100-01-01T00:00:00Z", nil)
	rangeRec := httptest.NewRecorder()
	s.auditListCheckpoints(rangeRec, rangeReq)
	var ranged struct {
		Count       int                  `json:"count"`
		Checkpoints []db.AuditCheckpoint `json:"checkpoints"`
	}
	if err := json.Unmarshal(rangeRec.Body.Bytes(), &ranged); err != nil || rangeRec.Code != 200 || ranged.Count != 2 {
		t.Fatalf("range checkpoints status=%d data=%+v err=%v", rangeRec.Code, ranged, err)
	}
	futureReq := httptest.NewRequest("GET", "/api/audit/checkpoints?since=2100-01-01T00:00:00Z", nil)
	futureRec := httptest.NewRecorder()
	s.auditListCheckpoints(futureRec, futureReq)
	var future struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(futureRec.Body.Bytes(), &future); err != nil || future.Count != 0 {
		t.Fatalf("future checkpoints = %+v err=%v", future, err)
	}
	badReq := httptest.NewRequest("GET", "/api/audit/checkpoints?since=not-time", nil)
	badRec := httptest.NewRecorder()
	s.auditListCheckpoints(badRec, badReq)
	if badRec.Code != 400 {
		t.Fatalf("invalid checkpoint since status=%d body=%s", badRec.Code, badRec.Body.String())
	}
}

func TestAllAuditCheckpointsPagesPastTwoHundred(t *testing.T) {
	s, _ := newTraceabilityExtraServer(t)
	ctx := context.Background()
	for i := 0; i < 205; i++ {
		cp := &db.AuditCheckpoint{
			Timestamp: "2026-12-20T00:00:00Z", LastEventID: 1, EventCount: 1,
			HeadHash: fmt.Sprintf("%064d", i),
			KeyID:    "test",
			Version:  1, Signature: fmt.Sprintf("%064d", i),
		}
		if _, err := s.m.pg.InsertAuditCheckpoint(ctx, cp); err != nil {
			t.Fatalf("insert checkpoint %d: %v", i, err)
		}
	}
	all, err := s.allAuditCheckpoints(ctx, 1000)
	if err != nil || len(all) != 205 {
		t.Fatalf("all checkpoints len=%d err=%v", len(all), err)
	}
}
