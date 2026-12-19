//go:build windows

package agent

import (
	"fmt"
	"os/exec"
	"os/user"
	"strings"
)

// restrictNewWorkspaceDir installs a fresh restrictive DACL for a newly created
// task directory. Only the current service account, SYSTEM, and Builtin
// Administrators keep full control; inherited ACEs are removed. Existing
// historical directories are never touched by this function.
func restrictNewWorkspaceDir(dir string) error {
	u, err := user.Current()
	if err != nil {
		return fmt.Errorf("resolve current user: %w", err)
	}
	sid := strings.TrimSpace(u.Uid)
	if !strings.HasPrefix(sid, "S-1-") {
		return fmt.Errorf("current user SID unavailable: %q", sid)
	}
	userGrant := "*" + sid + ":(OI)(CI)F"
	cmd := exec.Command("icacls", dir,
		"/inheritance:r",
		"/grant:r", userGrant,
		"/grant:r", "*S-1-5-18:(OI)(CI)F",
		"/grant:r", "*S-1-5-32-544:(OI)(CI)F",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("restrict workspace DACL %s: %w (%s)", dir, err, strings.TrimSpace(string(out)))
	}
	return nil
}
