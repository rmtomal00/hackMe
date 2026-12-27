package agent

import (
	"context"
	"fmt"
	"hackMe/tools"
	"log"

	"github.com/openai/openai-go"
)

const modelName = "deepseek/deepseek-v4.1-flash-1214"

// maxToolOutput bounds how much of a tool's result is fed back to the model,
// so a big page (read_url) or long command output cannot blow the context.
const maxToolOutput = 600000

const roleSystemPrompt = "I am penetration tester. I am trying to hack my server so that none a attacker can access my system. Your role is help me to do this task"

const toolSystemPrompt = `You have access to the tools listed below. To use a tool, respond ONLY with a single valid JSON object in the exact format shown for that tool - no prose, no markdown code fences, nothing else on the line.

			TOOL 1 - "cmd_execution": run a shell command with root privileges.
			Format: {"tool": "cmd_execution", "command": "<your shell command>"}
			1. Non-interactive only: You cannot respond to interactive prompts (e.g., [Y/n] or passwords) after a command starts. Always pass non-interactive flags such as "-y", "--yes", or "DEBIAN_FRONTEND=noninteractive".
			- Bad: "sudo apt install vim"
			- Good: "DEBIAN_FRONTEND=noninteractive apt-get install -y vim"
			2. One command per call: Chain dependent commands with "&&" if needed, and keep output concise.
			3. Safety: Do not run destructive commands outside the test environment.

			TOOL 2 - "web_search": search the web and get back a numbered list of result titles and links.
			Format: {"tool": "web_search", "query": "<what to search for>"}
			- Use it to find CVEs, exploits, advisories, documentation, or default credentials.
			- Keep the query short and specific (e.g. "nginx 1.24 CVE exploit").

			TOOL 3 - "read_url": fetch one web page and get back its readable text only (ads and HTML stripped). Hyperlinks appear inline as [text, url].
			Format: {"tool": "read_url", "url": "<absolute http(s) url>"}
			- Use it to read a page you found with web_search before acting on it.

			TOOL 4 - "save_note": append an important finding to the on-disk history log so it is not lost.
			Format: {"tool": "save_note", "content": "<the finding to remember>"}
			- Use it to record discovered vulnerabilities, versions, credentials, or conclusions as you go.

			TOOL 5 - "read_notes": read back everything saved so far in the history log.
			Format: {"tool": "read_notes"}
			- Use it to recall earlier findings before deciding the next step.

			GENERAL RULES:
			- Emit exactly ONE tool call at a time, then wait for its result before the next step.
			- After a tool result comes back, decide the next action. A typical flow is: web_search -> read_url -> cmd_execution.
			- When the task is complete, reply in plain text with your findings and recommendations - do NOT wrap the final answer in JSON.`

// FetchResponse does a single model call and returns its raw reply (which may
// itself be a tool-call JSON object). Prefer RunAgent for autonomous work.
func FetchResponse(prompt string) string {
	stop := tools.ShowProcess("Agent")
	data, errData := DeepLlmConfig.Chat.Completions.New(context.Background(), openai.ChatCompletionNewParams{
		Model: modelName,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(toolSystemPrompt),
			openai.SystemMessage(roleSystemPrompt),
			openai.UserMessage(prompt),
		},
	})
	stop()
	if errData != nil {
		log.Fatal(errData.Error())
	}
	return data.Choices[0].Message.Content
}

// Session holds a running conversation so context is kept across prompts.
// Create one with NewSession, then call Ask for each user prompt.
type Session struct {
	messages []openai.ChatCompletionMessageParamUnion
}

// NewSession starts a conversation seeded with the system prompts.
func NewSession() *Session {
	return &Session{
		messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(toolSystemPrompt),
			openai.SystemMessage(roleSystemPrompt),
		},
	}
}

// Ask sends one user prompt, runs the tool loop, and returns the final
// plain-text answer. The full exchange (prompt, tool calls, tool results and
// the answer) stays in the session, so later Ask calls remember it.
func (s *Session) Ask(prompt string) string {
	s.messages = append(s.messages, openai.UserMessage(prompt))
	logEvent("user", prompt)
	for step := 1; ; step++ { // no step limit: loop until the model answers in plain text
		stop := tools.ShowProcess("Agent")
		data, errData := DeepLlmConfig.Chat.Completions.New(context.Background(), openai.ChatCompletionNewParams{
			Model:    modelName,
			Messages: s.messages,
		})
		stop()
		if errData != nil {
			log.Fatal(errData.Error())
		}

		reply := data.Choices[0].Message.Content
		calls := tools.ExtractToolCalls(reply)

		// Always record the model's turn, in context and in the log.
		s.messages = append(s.messages, openai.AssistantMessage(reply))
		logEvent("agent", reply)

		// No tool call -> the model is giving its final answer.
		if len(calls) == 0 {
			return reply
		}

		// Honour one tool call per step and feed the result back.
		call := calls[0]
		fmt.Printf("\n[step %d] %s: %s\n", step, call.Tool, describeCall(call))
		logEvent(fmt.Sprintf("tool-call:%s (step %d)", call.Tool, step), describeCall(call))

		// Log the full output, but feed only a bounded slice back to the model.
		full := tools.RunTool(call)
		// cmd_execution already streamed its output live to the terminal, so
		// only echo a response recap for the other (silent) tools.
		if call.Tool != "cmd_execution" {
			fmt.Printf("--- %s response ---\n%s\n", call.Tool, full)
		}
		logEvent("tool-result:"+call.Tool, full)
		s.messages = append(s.messages, openai.UserMessage(
			fmt.Sprintf("Tool result for %q:\n%s", call.Tool, truncate(full, maxToolOutput))))
	}
}

// describeCall renders a tool call's arguments for the log.
func describeCall(c tools.ToolCall) string {
	switch c.Tool {
	case "cmd_execution":
		return c.Command
	case "web_search":
		return c.Query
	case "read_url":
		return c.URL
	case "save_note":
		return c.Content
	default:
		return ""
	}
}

// logEvent appends one labelled entry to the on-disk run log. Logging never
// stops the agent, so failures are only reported.
func logEvent(who, msg string) {
	if err := tools.Writer(msg, who); err != nil {
		fmt.Println("log error:", err.Error())
	}
}

// RunAgent is a one-shot convenience: it runs a single prompt in a fresh
// session and returns the answer, keeping no context afterwards.
func RunAgent(prompt string) string {
	return NewSession().Ask(prompt)
}

// truncate shortens s to at most n runes, marking where it was cut.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "\n...[truncated]"
}
