package db

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Arnoedxd/Arnoex/internal/toolregistry"
)

func TestBuiltinStandardToolCapabilitiesSeeded(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "tool-cap.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	list, err := d.ListToolCapabilities(context.Background())
	if err != nil {
		t.Fatalf("ListToolCapabilities: %v", err)
	}
	got := map[string]string{}
	for _, c := range list {
		got[c.ToolKey] = c.RequiredMode
	}
	for _, spec := range toolregistry.StandardAttackTools {
		if got[spec.Name] != spec.RequiredMode {
			t.Fatalf("capability %s = %q, want %s (all=%v)", spec.Name, got[spec.Name], spec.RequiredMode, got)
		}
	}
}
