package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Arnoedxd/Arnoex/internal/toolregistry"
)

// ToolCapability classifies one tool for mode-aware admission. Tools without
// an explicit row are still filtered by the intranet namespace policy in the
// server resolver; rows let operators classify MCP/custom tools explicitly.
type ToolCapability struct {
	ToolKey      string `json:"tool_key"`
	Domain       string `json:"domain"`
	RequiredMode string `json:"required_mode"`
	Note         string `json:"note,omitempty"`
	UpdatedAt    string `json:"updated_at"`
}

func NormalizeToolRequiredMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "any", "all":
		return "any", nil
	case "pentest", "standard", "normal":
		return "pentest", nil
	case "shell", "unrestricted", "lab", "lab_only":
		return "shell", nil
	case "disabled", "disable", "off", "none", "false":
		return "disabled", nil
	}
	return "", fmt.Errorf("required_mode 无效：可选 any / pentest / shell / disabled")
}

func (d *DB) GetToolCapability(ctx context.Context, key string) (*ToolCapability, error) {
	if d == nil || strings.TrimSpace(key) == "" {
		return nil, nil
	}
	var c ToolCapability
	err := d.QueryRowContext(ctx, `
SELECT tool_key, domain, required_mode, note, updated_at FROM tool_capabilities WHERE tool_key=$1`, key).
		Scan(&c.ToolKey, &c.Domain, &c.RequiredMode, &c.Note, &c.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (d *DB) SetToolCapability(ctx context.Context, key, domain, requiredMode, note string) (*ToolCapability, error) {
	if d == nil {
		return nil, fmt.Errorf("database is nil")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("tool_key 不能为空")
	}
	domain = strings.TrimSpace(domain)
	if domain == "" {
		domain = "external"
	}
	mode, err := NormalizeToolRequiredMode(requiredMode)
	if err != nil {
		return nil, err
	}
	if _, err := d.ExecContext(ctx, `
INSERT INTO tool_capabilities(tool_key, domain, required_mode, note)
VALUES ($1,$2,$3,$4)
ON CONFLICT(tool_key) DO UPDATE SET
  domain=excluded.domain,
  required_mode=excluded.required_mode,
  note=excluded.note,
  updated_at=(strftime('%Y-%m-%d %H:%M:%f','now') || '000000+00:00')`,
		key, domain, mode, strings.TrimSpace(note)); err != nil {
		return nil, err
	}
	return d.GetToolCapability(ctx, key)
}

func (d *DB) ListToolCapabilities(ctx context.Context) ([]*ToolCapability, error) {
	if d == nil {
		return nil, fmt.Errorf("database is nil")
	}
	rows, err := d.QueryContext(ctx, `
SELECT tool_key, domain, required_mode, note, updated_at FROM tool_capabilities ORDER BY tool_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*ToolCapability, 0)
	for rows.Next() {
		var c ToolCapability
		if err := rows.Scan(&c.ToolKey, &c.Domain, &c.RequiredMode, &c.Note, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, &c)
	}
	return out, rows.Err()
}

// SeedBuiltinToolCapabilities pins the standard external attack tools to the
// pentest mode so even extra/custom tool injection paths cannot hand them to
// an unrestricted task by accident.
func (d *DB) SeedBuiltinToolCapabilities(ctx context.Context) error {
	if d == nil {
		return fmt.Errorf("database is nil")
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, spec := range toolregistry.StandardAttackTools {
		if _, err := tx.ExecContext(ctx, `
INSERT OR IGNORE INTO tool_capabilities(tool_key, domain, required_mode, note)
VALUES ($1, $2, $3, $4)`, spec.Name, spec.Domain, spec.RequiredMode, spec.Description); err != nil {
			return err
		}
	}
	return tx.Commit()
}
