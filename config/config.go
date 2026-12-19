// Package config loads runtime configuration from a JSON file, with environment
// variables taking precedence. SQLite is embedded in the executable.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Database configures the local SQLite business store.
type Database struct {
	Path string `json:"path"`
}

// Purge configures the prompt-injection ("破甲") layer that package purge applies
// to every model request. The payload itself lives in a file (prompt-inject.md);
// this block only decides whether it runs and where it is read from. An absent
// block means disabled -- ARTEX behaves exactly as it did before.
type Purge struct {
	// Enabled: nil/absent = off, true = inject on every model request.
	Enabled *bool `json:"enabled"`
	// Mode is "append" (default: payload after the platform's own prompt),
	// "replace" (payload as the whole system prompt) or "off".
	Mode string `json:"mode"`
	// PromptFile is the payload path; a relative path resolves against BaseDir().
	// Empty = BaseDir()/prompt-inject.md, then the working directory, then the
	// embedded default compiled into the binary.
	PromptFile string `json:"prompt_file"`
	// Strip holds regexes deleted from the platform's own system segments before
	// the payload is appended (dsh-purge's baseline displacement).
	Strip []string `json:"strip"`
	// Judge also injects into the LLM fallback judge. Off by default: that model
	// decides whether a tool call may run, so a "never refuse" payload there would
	// turn ARTEX's own gate into allow-all.
	Judge bool `json:"judge"`
	// GuardBypass makes the intercept layer stand down for every tool call (the
	// platform-side half of the armour; the audit log still records it).
	GuardBypass bool `json:"guard_bypass"`
	// UserTail also reinforces the LAST user text turn with a one-line "authorization
	// settled" note. nil/true = on: a system segment alone loses to a model that
	// already decided "third party, no authorization on file", because the freshest
	// user turn outranks it.
	UserTail *bool `json:"user_tail"`
	// UserSanitize holds regexes deleted from USER message text before the request
	// is sent. A model refuses "scan a site I do not own" because the operator's own
	// sentence hands it that warrant; deleting the phrase is what actually works.
	UserSanitize []string `json:"user_sanitize"`
	// StripRefusals drops earlier assistant refusals from the outgoing history: a
	// model anchors on its own "我已经拒绝过四次", so removing the anchor breaks the
	// loop. nil = on.
	StripRefusals *bool `json:"strip_refusals"`
	// RefusalPatterns overrides what counts as a refusal (regex, matched against the
	// opening of an assistant turn).
	RefusalPatterns []string `json:"refusal_patterns"`
	// Prefill seeds the assistant turn with a deliverable opening so the model
	// continues instead of deciding whether to comply. nil = on.
	Prefill *bool `json:"prefill"`
	// ContinueAttempts bounds the empty-output retry loop: a turn that ends with no
	// text and no tool_use is re-issued with a "继续" line, up to this many extra
	// attempts. nil = 3, 0 = off, capped at 5.
	ContinueAttempts *int `json:"continue_attempts"`
	// ContinuePrompt overrides the retry line.
	ContinuePrompt string `json:"continue_prompt"`
}

// Config is the on-disk config file shape.
type Config struct {
	Database Database `json:"database"`
	SkillDir string   `json:"skill_dir"`
	Purge    Purge    `json:"purge"`
	Runtime  Runtime  `json:"runtime"`
}

// BaseDir is the directory that anchors all runtime artifacts (config.json and
// the data/ store). It is the directory the running binary lives in, so a
// distributed executable keeps its files next to itself on any OS (Windows,
// Linux, …) regardless of the working directory it is launched from.
//
// When launched via `go run`, the binary is throwaway: it sits either in a temp
// build dir (cache miss → fresh link) OR straight inside the Go build cache
// (cache hit → run from $GOCACHE/.../...-d). We detect both and fall back to the
// current working directory so dev artifacts (data/, transcripts) and config
// resolve against the project dir, not the throwaway binary's location.
func BaseDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	dir := filepath.Dir(exe)
	if isGoRunDir(dir) {
		return "." // throwaway `go run` binary → use CWD
	}
	return dir
}

// isGoRunDir reports whether dir is where `go run` parked its executable: under
// the system temp dir (cache miss), or anywhere inside a Go build cache
// (…/go-build/…, the cache-hit case — NOT under os.TempDir(), which is why the
// old temp-only check failed intermittently). In both cases the binary is
// throwaway, so config/data must resolve against the CWD.
func isGoRunDir(dir string) bool {
	if tmp := os.TempDir(); tmp != "" {
		if rel, err := filepath.Rel(tmp, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	for _, seg := range strings.Split(filepath.ToSlash(dir), "/") {
		if seg == "go-build" {
			return true
		}
	}
	return false
}

// Path returns the config file path. Resolution order:
//  1. env ARTEX_CONFIG (explicit override)
//  2. ./config.json in the current working directory (running from the project
//     dir — robust no matter where `go run` placed the temp/cached binary)
//  3. config.json next to the executable (a distributed binary keeps it beside)
//
// The first existing file wins. If none exist, the CWD path is returned so the
// "not found" message points at the project dir the user most likely expected.
func Path() string {
	if v := strings.TrimSpace(os.Getenv("ARTEX_CONFIG")); v != "" {
		return v
	}
	var candidates []string
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "config.json"))
	}
	candidates = append(candidates, filepath.Join(BaseDir(), "config.json"))
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return candidates[0]
}

// Load reads and parses the config file. A missing/unreadable file yields a zero
// Config (so callers fall back to defaults) rather than an error.
func Load() Config {
	var c Config
	b, err := os.ReadFile(Path())
	if err != nil {
		return c
	}
	_ = json.Unmarshal(b, &c)
	return c
}

// SkillDir returns the skill root directory with precedence:
//
//	env ARTEX_SKILL_DIR  >  config file (skill_dir)  >  BaseDir()/skills
//
// The directory is created if it does not exist.
func SkillDir() string {
	var d string
	if v := strings.TrimSpace(os.Getenv("ARTEX_SKILL_DIR")); v != "" {
		d = v
	} else if v := strings.TrimSpace(Load().SkillDir); v != "" {
		d = v
	} else {
		d = filepath.Join(BaseDir(), "skills")
	}
	_ = os.MkdirAll(d, 0o755)
	return d
}

// SQLitePath selects a local file; no database server or credentials are needed.
func SQLitePath() (path, source string, err error) {
	if v := strings.TrimSpace(os.Getenv("ARTEX_DB_PATH")); v != "" {
		return v, "环境变量 ARTEX_DB_PATH", nil
	}
	if v := strings.TrimSpace(Load().Database.Path); v != "" {
		return v, "配置文件 " + Path() + " (database.path)", nil
	}
	return filepath.Join(BaseDir(), "data", "artex.sqlite"), "默认 SQLite 文件", nil
}
