package tools

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/windows"
)

// ShellPrompt describes the cmd_execution shell to the model.
func ShellPrompt() string {
	privileges := "with Administrator privileges"
	if NeedsElevation() {
		privileges = "WITHOUT Administrator privileges (if a step needs them, tell the user to restart hackMe as Administrator)"
	}
	return `TOOL 1 - "cmd_execution": run a command in Windows PowerShell 5.1 on Windows, ` + privileges + `.
Format: {"tool": "cmd_execution", "command": "<your PowerShell command>"}
1. Use PowerShell/Windows commands, not Linux ones: no sudo, no apt. Install packages with winget.
2. Non-interactive only: never prompt. For winget use "--silent --accept-package-agreements --accept-source-agreements".
3. One command per call: chain with ";" ("&&" is NOT supported in PowerShell 5.1) and keep output concise.
4. Safety: do not run destructive commands outside the test environment.`
}

// authenticate is a no-op: on Windows, privileges belong to the whole process
// and are granted once, through UAC, when hackMe starts.
func authenticate() (string, error) { return "", nil }

// shellCommand builds the PowerShell invocation. The prefix makes output UTF-8
// and turns off progress bars, which would otherwise clutter captured output.
func shellCommand(cmdGiven string) *exec.Cmd {
	const setup = "$ProgressPreference='SilentlyContinue'; " +
		"try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false } catch {}; "
	return exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive",
		"-Command", setup+cmdGiven)
}

// killProcessTree kills the command and everything it spawned, falling back to
// killing just the process if taskkill fails.
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run() == nil {
		return
	}
	_ = cmd.Process.Kill()
}

// NeedsElevation reports whether hackMe is running without Administrator rights.
func NeedsElevation() bool {
	return !windows.GetCurrentProcessToken().IsElevated()
}

// RelaunchElevated shows the UAC prompt and, if accepted, starts hackMe again
// as Administrator in a new window. It returns an error if UAC is declined.
func RelaunchElevated() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	sysDir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}

	// Go through "cmd /k" so that the window stays open if hackMe exits with
	// an error, and "cd" explicitly so .env and history/ are still found.
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(filepath.Join(sysDir, "cmd.exe"))
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(fmt.Sprintf(`/k "cd /d "%s" && "%s""`, cwd, exe))
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, args, nil, windows.SW_SHOWNORMAL)
}
