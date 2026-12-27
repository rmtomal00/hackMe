package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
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

	// Stream the command's output live to the terminal AND capture it, so you
	// can see it is really working (not stuck) while it runs, and still get the
	// full text back for the log and the model.
	var out bytes.Buffer
	live := io.MultiWriter(os.Stdout, &out)
	cmd.Stdout = live
	cmd.Stderr = live

	fmt.Printf("$ %s\n", cmdGiven)
	err := cmd.Run()

	return out.String(), err
}

type ToolCall struct {
	Tool    string `json:"tool"`
	Command string `json:"command,omitempty"` // cmd_execution
	Query   string `json:"query,omitempty"`   // web_search
	URL     string `json:"url,omitempty"`     // read_url
	Content string `json:"content,omitempty"` // save_note
}

// toolCallRe matches a flat JSON object that carries a "tool" key (one level of
// nested braces allowed), regardless of which tool it names.
var toolCallRe = regexp.MustCompile(`\{[^{}]*"tool"\s*:\s*"[a-zA-Z_]+"(?:[^{}]|\{[^{}]*\})*\}`)

// ExtractToolCalls returns every tool call found in the model's reply, in order.
func ExtractToolCalls(text string) []ToolCall {
	matches := toolCallRe.FindAllString(text, -1)
	calls := make([]ToolCall, 0, len(matches))
	for _, raw := range matches {
		var call ToolCall
		if err := json.Unmarshal([]byte(raw), &call); err == nil && call.Tool != "" {
			calls = append(calls, call)
		}
	}
	return calls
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
