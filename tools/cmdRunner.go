package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// cmdTimeout caps how long one shell command may run. When it is hit, the
// command (and any children it spawned) is killed and whatever output it
// produced so far is returned to the agent, so a slow or hung command - a long
// scan, a brute-force, a stuck nc - cannot block the agent forever.
const cmdTimeout = 30 * time.Minute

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

	// Put the command in its own process group so that, on timeout, we can kill
	// the whole tree (sh and everything it spawned), not just the sh wrapper.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	// Show a "Cmd working..." process indicator while the command runs, so you
	// can see it is really working; it stops as soon as the command finishes.
	stop := ShowProcess("Cmd")
	defer stop()

	if err := cmd.Start(); err != nil {
		return out.String(), err
	}

	// cmd.Wait() closes the output pipes and waits for the copier goroutines,
	// so once it returns - whether the command finished or was killed - the
	// buffer holds all output captured so far and is safe to read.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		return out.String(), err

	case <-time.After(cmdTimeout):
		killProcessTree(cmd)
		<-done // let Wait() return so the buffer is fully flushed
		result := out.String() +
			fmt.Sprintf("\n...[command killed after %s timeout; output above is only what it produced in that time]", cmdTimeout)
		return result, fmt.Errorf("command timed out after %s and was killed", cmdTimeout)
	}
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

type ToolCall struct {
	Tool    string `json:"tool"`
	Command string `json:"command,omitempty"` // cmd_execution
	Query   string `json:"query,omitempty"`   // web_search
	URL     string `json:"url,omitempty"`     // read_url
	Content string `json:"content,omitempty"` // save_note
}

// ExtractToolCalls returns every tool call found in the model's reply, in order.
//
// It locates balanced {...} objects with a string-aware scan (see
// findJSONObjects) rather than a regex, because a tool call's arguments can
// themselves contain braces - a cmd_execution whose command is a Python
// script or a heredoc, for example. A regex that balances braces cannot tell
// those apart from the object's own braces, so it would fail to match the call
// and the loop would mistake a "please run this" turn for the final answer.
func ExtractToolCalls(text string) []ToolCall {
	objs := findJSONObjects(text)
	calls := make([]ToolCall, 0, len(objs))
	for _, raw := range objs {
		var call ToolCall
		if err := json.Unmarshal([]byte(raw), &call); err == nil && call.Tool != "" {
			calls = append(calls, call)
		}
	}
	return calls
}

// findJSONObjects returns each balanced, top-level {...} substring of text. It
// tracks when the scan is inside a double-quoted JSON string (honouring
// backslash escapes) so that braces or quotes inside a string value are not
// counted as structure. Nesting is handled to any depth.
func findJSONObjects(text string) []string {
	var objs []string
	depth, start := 0, -1
	inStr, esc := false, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 && start >= 0 {
					objs = append(objs, text[start:i+1])
					start = -1
				}
			}
		}
	}
	return objs
}

// ExtractCmdExecution returns the first cmd_execution call, if any.
func ExtractCmdExecution(text string) (*ToolCall, bool) {
	for _, call := range ExtractToolCalls(text) {
		if call.Tool == "cmd_execution" {
			c := call
			return &c, true
		}
	}
	return nil, false
}

// RunTool dispatches a tool call to its implementation and returns the result
// as text to feed back to the model. Unknown tools yield an error string.
func RunTool(call ToolCall) string {
	switch call.Tool {
	case "cmd_execution":
		out, err := CheckPackageOrIfNotInstallYouCanInstall(call.Command)
		if err != nil {
			return fmt.Sprintf("cmd_execution error: %v\n%s", err, out)
		}
		return out

	case "web_search":
		items := GetDataFromOnline(call.Query)
		if len(items) == 0 {
			return "web_search: no results"
		}
		var b strings.Builder
		for i, it := range items {
			fmt.Fprintf(&b, "%d. %s -> %s\n", i+1, it.Title, it.Link)
		}
		return b.String()

	case "read_url":
		text := GetDataFromUrl(call.URL)
		if text == "" {
			return "read_url: empty page or fetch failed"
		}
		return text

	case "save_note":
		if strings.TrimSpace(call.Content) == "" {
			return "save_note: nothing to save"
		}
		if err := Writer(call.Content, "agent"); err != nil {
			return fmt.Sprintf("save_note error: %v", err)
		}
		return "save_note: saved to history"

	case "read_notes":
		notes := Reader()
		if strings.TrimSpace(notes) == "" {
			return "read_notes: no notes saved yet"
		}
		return notes

	default:
		return fmt.Sprintf("unknown tool: %q", call.Tool)
	}
}
