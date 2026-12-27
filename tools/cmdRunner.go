package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
)

func CheckPackageOrIfNotInstallYouCanInstall(cmdGiven string) (string, error) {
	// 1. Authenticate / refresh sudo timestamp via stdin.
	login := exec.Command("sudo", "-S", "-p", "", "-v")
	login.Stdin = bytes.NewBufferString(os.Getenv("ROOT_PASS"))
	var loginErr bytes.Buffer
	login.Stderr = &loginErr
	if err := login.Run(); err != nil {
		return loginErr.String(), fmt.Errorf("sudo auth failed: %w", err)
	}

	// 2. Run the actual command now that the sudo ticket is cached.
	cmd := exec.Command("sh", "-c", cmdGiven) // or "sudo", "sh", "-c", cmdGiven
	cmd.Stdin = os.Stdin

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	stop := ShowProcess("Cmd")
	err := cmd.Run()
	stop()

	return out.String(), err
}

type ToolCall struct {
	Tool    string `json:"tool"`
	Command string `json:"command"`
}

var cmdToolRe = regexp.MustCompile(`\{[^{}]*"tool"\s*:\s*"cmd_execution"(?:[^{}]|\{[^{}]*\})*\}`)

func ExtractCmdExecution(text string) (*ToolCall, bool) {
	matches := cmdToolRe.FindAllString(text, -1)
	for _, raw := range matches {
		var call ToolCall
		if err := json.Unmarshal([]byte(raw), &call); err == nil && call.Tool == "cmd_execution" {
			return &call, true
		}
	}
	return nil, false
}
