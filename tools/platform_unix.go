//go:build !windows

package tools

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// ShellPrompt describes the cmd_execution shell to the model.
func ShellPrompt() string {
	return `TOOL 1 - "cmd_execution": run a shell command with root privileges.
Format: {"tool": "cmd_execution", "command": "<your shell command>"}
1. Non-interactive only: always use flags like "-y", "--yes", or "DEBIAN_FRONTEND=noninteractive".
2. One command per call: chain dependent commands with "&&" and keep output concise.
3. Safety: do not run destructive commands outside the test environment.`
}

// authenticate refreshes the sudo timestamp, passing the password via stdin.
func authenticate() (string, error) {
	login := exec.Command("sudo", "-S", "-p", "", "-v")
	login.Stdin = bytes.NewBufferString(os.Getenv("ROOT_PASS"))
	var loginErr bytes.Buffer
	login.Stderr = &loginErr
	if err := login.Run(); err != nil {
		return loginErr.String(), fmt.Errorf("sudo auth failed: %w", err)
	}
	return "", nil
}

// shellCommand builds the shell invocation. The command gets its own process
// group so that, on timeout, we can kill the whole tree (sh and everything it
// spawned), not just the sh wrapper.
func shellCommand(cmdGiven string) *exec.Cmd {
	cmd := exec.Command("sh", "-c", cmdGiven)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// killProcessTree sends SIGKILL to the command's whole process group, falling
// back to killing just the process if the group id cannot be resolved.
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if pgid, err := syscall.Getpgid(cmd.Process.Pid); err == nil {
		if syscall.Kill(-pgid, syscall.SIGKILL) == nil {
			return
		}
	}
	_ = cmd.Process.Kill()
}

// NeedsElevation is always false here: sudo handles privileges per command.
func NeedsElevation() bool { return false }

// RelaunchElevated is only meaningful on Windows.
func RelaunchElevated() error {
	return fmt.Errorf("relaunching elevated is only supported on Windows")
}
