package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// prepareTaskWorkspace creates and validates the per-task/per-intent working
// directory under base/tasks/<taskID>[/i<intentID>].
//
// The path is built only from server-side numeric IDs (never user paths) and
// every component is checked for symlinks / non-directories before use. New
// directories are created 0700 on Unix; existing historical directories are
// not recursively chmodded, so startup never rewrites platform ACLs.
func prepareTaskWorkspace(base string, taskID, intentID int64) (string, error) {
	if taskID <= 0 {
		return "", fmt.Errorf("task id must be positive")
	}
	if intentID < 0 {
		return "", fmt.Errorf("intent id must be non-negative")
	}
	if base == "" {
		return "", fmt.Errorf("workspace base is empty")
	}
	baseAbs, err := filepath.Abs(base)
	if err != nil {
		return "", fmt.Errorf("resolve workspace base: %w", err)
	}
	if err := os.MkdirAll(baseAbs, 0o700); err != nil {
		return "", fmt.Errorf("create workspace base: %w", err)
	}
	resolvedBase, err := filepath.EvalSymlinks(baseAbs)
	if err != nil {
		return "", fmt.Errorf("resolve workspace base symlink: %w", err)
	}
	if info, err := os.Stat(resolvedBase); err != nil || !info.IsDir() {
		if err != nil {
			return "", fmt.Errorf("stat workspace base: %w", err)
		}
		return "", fmt.Errorf("workspace base is not a directory")
	}

	cur := resolvedBase
	components := []string{"tasks", strconv.FormatInt(taskID, 10)}
	if intentID > 0 {
		components = append(components, "i"+strconv.FormatInt(intentID, 10))
	}
	for _, name := range components {
		next := filepath.Join(cur, name)
		info, statErr := os.Lstat(next)
		switch {
		case statErr == nil:
			if info.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("workspace path component is a symlink: %s", next)
			}
			if !info.IsDir() {
				return "", fmt.Errorf("workspace path component is not a directory: %s", next)
			}
		case os.IsNotExist(statErr):
			if mkErr := os.Mkdir(next, 0o700); mkErr != nil {
				if !os.IsExist(mkErr) {
					return "", fmt.Errorf("create workspace component %s: %w", next, mkErr)
				}
			}
			if chErr := restrictNewWorkspaceDir(next); chErr != nil {
				return "", fmt.Errorf("restrict workspace component %s: %w", next, chErr)
			}
			info, statErr = os.Lstat(next)
			if statErr != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("workspace path component is invalid after create: %s", next)
			}
		default:
			return "", fmt.Errorf("stat workspace component %s: %w", next, statErr)
		}
		cur = next
	}
	return cur, nil
}
