package db

import (
	"strconv"
	"testing"
)

func TestFindingIdentityAndCYBSync(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()

	tk, err := d.CreateTask("finding identity test", "identity", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(tk.ID)
	seqValue := func(source string) int64 {
		raw, _, _ := d.GetSetting(findingSeqKey(source))
		n, _ := strconv.ParseInt(raw, 10, 64)
		return n
	}
	startARNOEX, startCYB := seqValue(FindingSourceARNOEX), seqValue(FindingSourceCYB)

	// Native Arnoex finding: per-source sequence starts at 1.
	nativeNode, err := d.Exploration(tk.ExplorationID).AddNode(KindFinding, map[string]any{
		"vulnclass": "XSS", "name": "native one", "severity": "high", "summary": "native", "evidence": "poc",
	}, 5, "confirmed", "work#1", nil)
	if err != nil {
		t.Fatal(err)
	}
	nativeID, err := d.AddFinding(tk.ID, nativeNode, "XSS", "native one", "high", "native", "poc", "work#1", nil)
	if err != nil {
		t.Fatal(err)
	}
	nf, err := d.GetFinding(nativeID)
	if err != nil {
		t.Fatal(err)
	}
	wantARNOEX1 := startARNOEX + 1
	if nf.Source != FindingSourceARNOEX || nf.PublicID != FindingPublicID(FindingSourceARNOEX, wantARNOEX1) || nf.SourceSeq != wantARNOEX1 {
		t.Fatalf("unexpected native identity: source=%q seq=%d public=%q", nf.Source, nf.SourceSeq, nf.PublicID)
	}

	// CYB mirror node only exists in exploration_nodes until EnsureCYBFindings runs.
	cybPayload := map[string]any{
		"vulnclass": "BOLA", "name": "cyb finding", "severity": "medium", "summary": "cyb summary",
		"evidence": map[string]any{"by": "cyb", "detail": "cyb evidence"},
	}
	cybNode, err := d.Exploration(tk.ExplorationID).AddNode(KindFinding, cybPayload, 9, "confirmed", "cyb", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.EnsureCYBFindings(); err != nil {
		t.Fatal(err)
	}
	// Idempotent: a second sync must not create another row.
	if err := d.EnsureCYBFindings(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := d.QueryRow(`SELECT count(*) FROM findings WHERE node_id=$1`, cybNode).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("CYB finding rows = %d, want 1", count)
	}
	var cybID int64
	if err := d.QueryRow(`SELECT id FROM findings WHERE node_id=$1`, cybNode).Scan(&cybID); err != nil {
		t.Fatal(err)
	}
	cf, err := d.GetFinding(cybID)
	if err != nil {
		t.Fatal(err)
	}
	wantCYB1 := startCYB + 1
	if cf.Source != FindingSourceCYB || cf.PublicID != FindingPublicID(FindingSourceCYB, wantCYB1) || cf.SourceSeq != wantCYB1 {
		t.Fatalf("unexpected CYB identity: source=%q seq=%d public=%q", cf.Source, cf.SourceSeq, cf.PublicID)
	}
	if cf.TaskID == nil || *cf.TaskID != tk.ID {
		t.Fatalf("CYB task_id = %v, want %d", cf.TaskID, tk.ID)
	}
	if cf.Name != "cyb finding" || cf.Severity != "medium" || cf.Summary != "cyb summary" || cf.Evidence != "cyb evidence" {
		t.Fatalf("CYB fields not backfilled: %+v", cf)
	}

	// Per-source counters stay independent: next ARNOEX is +1, next CYB is +1.
	native2Node, err := d.Exploration(tk.ExplorationID).AddNode(KindFinding, map[string]any{
		"vulnclass": "SQLi", "name": "native two", "severity": "low", "summary": "native two", "evidence": "poc2",
	}, 5, "confirmed", "work#2", nil)
	if err != nil {
		t.Fatal(err)
	}
	native2, err := d.AddFinding(tk.ID, native2Node, "SQLi", "native two", "low", "native two", "poc2", "work#2", nil)
	if err != nil {
		t.Fatal(err)
	}
	nf2, _ := d.GetFinding(native2)
	if nf2.PublicID != FindingPublicID(FindingSourceARNOEX, wantARNOEX1+1) {
		t.Fatalf("second native public_id = %q, want %q", nf2.PublicID, FindingPublicID(FindingSourceARNOEX, wantARNOEX1+1))
	}

	meta, err := d.FindingMetaByNodeID(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if m := meta[cybNode]; m.ID != cybID || m.PublicID != cf.PublicID || m.Source != FindingSourceCYB {
		t.Fatalf("CYB meta not populated: %+v", m)
	}

	// Public IDs resolve back to the internal finding handle.
	if got, err := d.FindingIDByPublicID(cf.PublicID); err != nil || got != cybID {
		t.Fatalf("FindingIDByPublicID = %d, %v; want %d", got, err, cybID)
	}
}
