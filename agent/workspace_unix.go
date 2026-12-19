//go:build !windows

package agent

import "os"

func restrictNewWorkspaceDir(dir string) error {
	return os.Chmod(dir, 0o700)
}
