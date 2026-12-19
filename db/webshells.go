package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// WebShell is one managed remote-administration shell record. TaskID 0 means
// the record is not attached to any task (generated standalone from the
// workbench). Records are stored independently from regular pentest findings.
type WebShell struct {
	ID           int64  `json:"id"`
	TaskID       int64  `json:"task_id"`
	Name         string `json:"name"`
	Filename     string `json:"filename"`
	URL          string `json:"url"`
	Method       string `json:"method"`
	Language     string `json:"language"`
	Tool         string `json:"tool"`
	Protocol     string `json:"protocol"`
	Param        string `json:"param"`
	SecretKey    string `json:"secret_key"`
	ExecTemplate string `json:"exec_template"`
	// Payload stores the generated artifact in an encoded/encrypted form so no
	// plaintext signature sits in the database file. It is never serialized to
	// the API; HasPayload reports its presence, PayloadSHA256 is the checksum of
	// the decoded plaintext, PayloadEncoding is "aead-v1" or legacy "flate-b64".
	Payload         []byte            `json:"-"`
	HasPayload      bool              `json:"has_payload"`
	PayloadEncoding string            `json:"payload_encoding"`
	PayloadSHA256   string            `json:"payload_sha256"`
	Headers         map[string]string `json:"headers"`
	LocalPath       string            `json:"local_path"`
	RemotePath      string            `json:"remote_path"`
	Status          string            `json:"status"`
	LastCheck       *time.Time        `json:"last_check,omitempty"`
	LastOutput      string            `json:"last_output"`
	Notes           string            `json:"notes"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// WebShellTemplate is a user-defined generator template rendered with the same
// {{password}} / {{key}} placeholders as the built-in presets.
type WebShellTemplate struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	NKey        string    `json:"nkey"`
	Language    string    `json:"language"`
	Tool        string    `json:"tool"`
	Protocol    string    `json:"protocol"`
	Param       string    `json:"param"`
	Ext         string    `json:"ext"`
	Description string    `json:"description"`
	Content     string    `json:"content"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const webShellCols = `id, task_id, name, filename, url, method, language, tool, protocol, param, secret_key, exec_template, payload, payload_encoding, payload_sha256, headers, local_path, remote_path, status, last_check, last_output, notes, created_at, updated_at`

func scanWebShell(sc interface{ Scan(...any) error }) (*WebShell, error) {
	var w WebShell
	var headers []byte
	if err := sc.Scan(
		&w.ID, &w.TaskID, &w.Name, &w.Filename, &w.URL, &w.Method, &w.Language, &w.Tool,
		&w.Protocol, &w.Param, &w.SecretKey, &w.ExecTemplate, &w.Payload, &w.PayloadEncoding, &w.PayloadSHA256, &headers,
		&w.LocalPath, &w.RemotePath, &w.Status, &w.LastCheck, &w.LastOutput,
		&w.Notes, &w.CreatedAt, &w.UpdatedAt,
	); err != nil {
		return nil, err
	}
	w.HasPayload = len(w.Payload) > 0
	w.Headers = map[string]string{}
	if len(headers) > 0 {
		_ = json.Unmarshal(headers, &w.Headers)
	}
	return &w, nil
}

func normalizeWebShellRecord(w *WebShell) error {
	if w == nil {
		return errors.New("webshell: nil record")
	}
	if w.Method = strings.ToUpper(strings.TrimSpace(w.Method)); w.Method == "" {
		w.Method = "POST"
	}
	if w.Language = strings.ToLower(strings.TrimSpace(w.Language)); w.Language == "" {
		w.Language = "php"
	}
	if w.Tool = strings.ToLower(strings.TrimSpace(w.Tool)); w.Tool == "" {
		w.Tool = "custom"
	}
	if w.Protocol = strings.ToLower(strings.TrimSpace(w.Protocol)); w.Protocol == "" {
		w.Protocol = "raw"
	}
	if w.Status = strings.TrimSpace(w.Status); w.Status == "" {
		w.Status = "generated"
	}
	if w.Headers == nil {
		w.Headers = map[string]string{}
	}
	if len(w.Payload) > 0 && strings.TrimSpace(w.PayloadEncoding) == "" {
		w.PayloadEncoding = "flate-b64"
	}
	if w.TaskID < 0 {
		return errors.New("webshell: task_id must be >= 0")
	}
	return nil
}

// CreateWebShell inserts a managed shell record and returns the stored row.
func (d *DB) CreateWebShell(w *WebShell) (*WebShell, error) {
	if err := normalizeWebShellRecord(w); err != nil {
		return nil, err
	}
	headers, err := json.Marshal(w.Headers)
	if err != nil {
		return nil, fmt.Errorf("webshell: marshal headers: %w", err)
	}
	var id int64
	if err := d.QueryRow(`
INSERT INTO webshells(task_id, name, filename, url, method, language, tool, protocol, param, secret_key, exec_template, payload, payload_encoding, payload_sha256, headers, local_path, remote_path, status, notes)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
RETURNING id`,
		w.TaskID, w.Name, w.Filename, w.URL, w.Method, w.Language, w.Tool, w.Protocol, w.Param,
		w.SecretKey, w.ExecTemplate, w.Payload, w.PayloadEncoding, w.PayloadSHA256, string(headers), w.LocalPath, w.RemotePath, w.Status, w.Notes,
	).Scan(&id); err != nil {
		return nil, err
	}
	return d.GetWebShell(id)
}

// GetWebShell returns one record or nil when it does not exist.
func (d *DB) GetWebShell(id int64) (*WebShell, error) {
	w, err := scanWebShell(d.QueryRow(`SELECT `+webShellCols+` FROM webshells WHERE id=$1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return w, err
}

// ListWebShells lists records newest-first. taskID=0 returns every record;
// a positive taskID restricts the list to that task.
func (d *DB) ListWebShells(taskID int64) ([]*WebShell, error) {
	query := `SELECT ` + webShellCols + ` FROM webshells`
	args := []any{}
	if taskID > 0 {
		query += ` WHERE task_id=$1`
		args = append(args, taskID)
	}
	query += ` ORDER BY id DESC`
	rows, err := d.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*WebShell{}
	for rows.Next() {
		w, err := scanWebShell(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// UpdateWebShell overwrites the mutable fields of an existing record.
func (d *DB) UpdateWebShell(w *WebShell) (*WebShell, error) {
	if w == nil || w.ID <= 0 {
		return nil, errors.New("webshell: invalid id")
	}
	if err := normalizeWebShellRecord(w); err != nil {
		return nil, err
	}
	headers, err := json.Marshal(w.Headers)
	if err != nil {
		return nil, fmt.Errorf("webshell: marshal headers: %w", err)
	}
	res, err := d.Exec(`
UPDATE webshells SET task_id=$2, name=$3, filename=$4, url=$5, method=$6, language=$7, tool=$8,
 protocol=$9, param=$10, secret_key=$11, exec_template=$12, headers=$13,
 local_path=$14, remote_path=$15, status=$16, notes=$17,
 updated_at=(strftime('%Y-%m-%d %H:%M:%f','now') || '000000+00:00')
WHERE id=$1`,
		w.ID, w.TaskID, w.Name, w.Filename, w.URL, w.Method, w.Language, w.Tool, w.Protocol, w.Param,
		w.SecretKey, w.ExecTemplate, string(headers), w.LocalPath, w.RemotePath, w.Status, w.Notes,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, sql.ErrNoRows
	}
	return d.GetWebShell(w.ID)
}

// TouchWebShell records the outcome of a connection test or command execution.
func (d *DB) TouchWebShell(id int64, status, lastOutput string) error {
	_, err := d.Exec(`
UPDATE webshells SET status=$2, last_output=$3, last_check=now(),
 updated_at=(strftime('%Y-%m-%d %H:%M:%f','now') || '000000+00:00')
WHERE id=$1`, id, status, lastOutput)
	return err
}

// DeleteWebShell removes a record.
func (d *DB) DeleteWebShell(id int64) error {
	_, err := d.Exec(`DELETE FROM webshells WHERE id=$1`, id)
	return err
}

const webShellTemplateCols = `id, name, nkey, language, tool, protocol, param, ext, description, content, created_at, updated_at`

func scanWebShellTemplate(sc interface{ Scan(...any) error }) (*WebShellTemplate, error) {
	var t WebShellTemplate
	if err := sc.Scan(&t.ID, &t.Name, &t.NKey, &t.Language, &t.Tool, &t.Protocol, &t.Param, &t.Ext, &t.Description, &t.Content, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

// CreateWebShellTemplate inserts a user-defined generator template.
func (d *DB) CreateWebShellTemplate(t *WebShellTemplate) (*WebShellTemplate, error) {
	if t == nil {
		return nil, errors.New("webshell: nil template")
	}
	name := strings.TrimSpace(t.Name)
	if name == "" {
		return nil, errors.New("webshell: template name is required")
	}
	nkey := strings.TrimSpace(t.NKey)
	if nkey == "" {
		nkey = templateSlug(name)
	}
	if nkey == "" {
		return nil, errors.New("webshell: template key is required")
	}
	if strings.TrimSpace(t.Content) == "" {
		return nil, errors.New("webshell: template content is required")
	}
	if strings.TrimSpace(t.Language) == "" {
		t.Language = "php"
	}
	if strings.TrimSpace(t.Tool) == "" {
		t.Tool = "custom"
	}
	if strings.TrimSpace(t.Protocol) == "" {
		t.Protocol = "raw"
	}
	if strings.TrimSpace(t.Ext) == "" {
		t.Ext = t.Language
	}
	var id int64
	if err := d.QueryRow(`
INSERT INTO webshell_templates(name, nkey, language, tool, protocol, param, ext, description, content)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
RETURNING id`, name, nkey, t.Language, t.Tool, t.Protocol, t.Param, t.Ext, t.Description, t.Content).Scan(&id); err != nil {
		return nil, err
	}
	return d.GetWebShellTemplate(id)
}

// GetWebShellTemplate returns one template by id or nil when missing.
func (d *DB) GetWebShellTemplate(id int64) (*WebShellTemplate, error) {
	t, err := scanWebShellTemplate(d.QueryRow(`SELECT `+webShellTemplateCols+` FROM webshell_templates WHERE id=$1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return t, err
}

// ListWebShellTemplates returns templates newest-first.
func (d *DB) ListWebShellTemplates() ([]*WebShellTemplate, error) {
	rows, err := d.Query(`SELECT ` + webShellTemplateCols + ` FROM webshell_templates ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*WebShellTemplate{}
	for rows.Next() {
		t, err := scanWebShellTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteWebShellTemplate removes a template by id.
func (d *DB) DeleteWebShellTemplate(id int64) error {
	_, err := d.Exec(`DELETE FROM webshell_templates WHERE id=$1`, id)
	return err
}

func templateSlug(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case !prevDash && b.Len() > 0:
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
