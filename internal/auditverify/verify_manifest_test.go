package auditverify

import (
	"encoding/hex"
	"testing"

	"github.com/Arnoedxd/Arnoex/db"
)

func TestManifestSHA256DeterminismAndSensitivity(t *testing.T) {
	const exportedAt = "2026-01-01T00:00:00Z"
	events := []*db.AuditEvent{{ID: 1, EventType: "task.created", Payload: []byte(`{}`)}}
	checkpoints := []*db.AuditCheckpoint{{LastEventID: 1, EventCount: 1}}

	baseline := ManifestSHA256(ExportFormat, exportedAt, events, checkpoints)
	if _, err := hex.DecodeString(baseline); err != nil || len(baseline) != 64 {
		t.Fatalf("expected 64 hexadecimal characters, got %q", baseline)
	}
	if got := ManifestSHA256(ExportFormat, exportedAt, events, checkpoints); got != baseline {
		t.Fatalf("identical inputs produced different hashes: %s and %s", baseline, got)
	}

	if ManifestSHA256(ExportFormat, "2026-01-01T00:00:01Z", events, checkpoints) == baseline {
		t.Error("changing exportedAt did not change the hash")
	}
	changedEvent := *events[0]
	changedEvent.EventType = "task.updated"
	if ManifestSHA256(ExportFormat, exportedAt, []*db.AuditEvent{&changedEvent}, checkpoints) == baseline {
		t.Error("changing EventType did not change the hash")
	}
	changedCheckpoint := *checkpoints[0]
	changedCheckpoint.EventCount++
	if ManifestSHA256(ExportFormat, exportedAt, events, []*db.AuditCheckpoint{&changedCheckpoint}) == baseline {
		t.Error("changing EventCount did not change the hash")
	}
}
