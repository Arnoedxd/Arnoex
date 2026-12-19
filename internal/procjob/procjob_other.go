//go:build !windows

// Package procjob is a Windows-only safety net: it puts ARTEX into a
// kill-on-close Job Object so its descendants die with it. Other platforms get a
// no-op — their shells already get SIGKILL on context cancel, and ARTEX's shipped
// target is Windows.
package procjob

// Attach is a no-op outside Windows.
func Attach() (string, error) { return "procjob: 非 Windows 平台，跳过 job object", nil }

// Enabled always reports false outside Windows.
func Enabled() bool { return false }

// Status is empty outside Windows.
func Status() string { return "" }