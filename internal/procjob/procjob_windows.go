//go:build windows

// Package procjob puts the ARNOEX process into a Windows Job Object with
// KILL_ON_JOB_CLOSE, so every descendant it spawns — cmd, powershell, curl,
// nmap, python, MCP clients, everything a tool call starts — is torn down by the
// kernel the moment this process disappears.
//
// Why this is needed: the agent SDK runs shell commands with exec.CommandContext.
// When a command times out (or the platform is stopped), only the DIRECT child is
// killed; anything that child already started keeps running. Those orphans sit
// there burning CPU and memory — one was caught holding 3.3 GB after an MCP call
// stalled. A kill-on-close job closes that hole for every exit path at once:
//
//   - graceful stop (CTRL_BREAK → SIGTERM → main returns): the job handle is
//     closed when the process object is destroyed
//   - panic / os.Exit: same
//   - taskkill /F, Task Manager "End task", crash: the kernel closes every handle
//     of a dying process, so the job is terminated too
//
// Descendants join automatically: a child created by a process that is already in
// a job inherits that job unless it asks for CREATE_BREAKAWAY_FROM_JOB, and the
// SDK never does. That is why this needs no change to the command-spawning code.
package procjob

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// JOBOBJECTINFOCLASS = 9
	jobObjectExtendedLimitInformation = 9
	// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	limitKillOnJobClose = 0x00002000
)

var (
	procIsProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

	mu      sync.RWMutex
	job     windows.Handle
	status  string
)

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type basicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type extendedLimitInformation struct {
	BasicLimitInformation basicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// Attach creates the kill-on-close job and assigns the current process to it.
// Idempotent. Returns a short human-readable status for the startup log.
func Attach() (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if job != 0 {
		return status, nil
	}

	inJob, _ := isInAnyJob()
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return "", fmt.Errorf("CreateJobObject: %w", err)
	}

	info := extendedLimitInformation{}
	info.BasicLimitInformation.LimitFlags = limitKillOnJobClose
	if _, err := windows.SetInformationJobObject(
		h,
		jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		windows.CloseHandle(h)
		return "", fmt.Errorf("SetInformationJobObject(kill-on-close): %w", err)
	}

	self, err := windows.GetCurrentProcess()
	if err != nil {
		windows.CloseHandle(h)
		return "", fmt.Errorf("GetCurrentProcess: %w", err)
	}
	if err := windows.AssignProcessToJobObject(h, self); err != nil {
		windows.CloseHandle(h)
		if inJob {
			return "", fmt.Errorf("AssignProcessToJobObject: %w (进程已在外层 Job 中且不允许嵌套；换一个启动方式，例如直接双击 exe 或用 start.bat)", err)
		}
		return "", fmt.Errorf("AssignProcessToJobObject: %w", err)
	}

	job = h
	status = "kill-on-close job attached：ARNOEX 退出（含被强杀）时内核会一并终止它启动的所有子进程"
	return status, nil
}

// Enabled reports whether the job is in force.
func Enabled() bool {
	mu.RLock()
	defer mu.RUnlock()
	return job != 0
}

// Status returns the last attach status line ("" when not attached).
func Status() string {
	mu.RLock()
	defer mu.RUnlock()
	return status
}

// isInAnyJob asks the kernel whether this process already belongs to a job.
func isInAnyJob() (bool, error) {
	var inJob int32
	r, _, err := procIsProcessInJob.Call(uintptr(windows.CurrentProcess()), 0, uintptr(unsafe.Pointer(&inJob)))
	if r == 0 {
		return false, err
	}
	return inJob != 0, nil
}