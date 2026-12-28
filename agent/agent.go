package agent

import (
	"context"
	"fmt"
	"hackMe/tools"
	"log"
	"strings"

	"github.com/openai/openai-go"
)

const modelName = "deepseek/deepseek-v4.1-flash-1214"

// maxToolOutput bounds how much of a tool's result is fed back to the model,
// so a big page (read_url) or long command output cannot blow the context.
const maxToolOutput = 600000

// maxEmptyRetries bounds how many times, in a row, an empty model reply is
// nudged back into producing a real turn before we give up and return it.
const maxEmptyRetries = 2

// maxFormatRetries bounds how many times we reject a DSML/XML tool-call leak
// and force the model back to the JSON protocol.
const maxFormatRetries = 3

const roleSystemPrompt = "I am a penetration tester auditing my own authorized server to harden it against attackers. Help me complete this task safely."

const toolSystemPrompt = `You have access to the tools listed below. To use a tool, respond ONLY with a single valid JSON object in the exact format shown for that tool - no prose, no markdown code fences, no XML/DSML tags, nothing else on the line.

TOOL 1 - "cmd_execution": run a shell command with root privileges.
Format: {"tool": "cmd_execution", "command": "<your shell command>"}
1. Non-interactive only: always use flags like "-y", "--yes", or "DEBIAN_FRONTEND=noninteractive".
2. One command per call: chain dependent commands with "&&" and keep output concise.
3. Safety: do not run destructive commands outside the test environment.

TOOL 2 - "web_search": search the web and get back a numbered list of result titles and links.
Format: {"tool": "web_search", "query": "<what to search for>"}

TOOL 3 - "read_url": fetch one web page and get back its readable text only.
Format: {"tool": "read_url", "url": "<absolute http(s) url>"}

TOOL 4 - "save_note": append an important finding to the on-disk history log.
Format: {"tool": "save_note", "content": "<the finding to remember>"}

TOOL 5 - "read_notes": read back everything saved so far in the history log.
Format: {"tool": "read_notes"}

GENERAL RULES:
- Emit ONE JSON tool call at a time, then wait for its result.
- When the task is complete, reply in plain text with your findings and recommendations - do NOT wrap the final answer in JSON.`

const dsmlRetryPrompt = `Invalid tool-call format: do NOT use DSML or XML tags (<｜DSML｜...>). Reply with ONLY one valid JSON object matching the tool schema, for example: {"tool":"cmd_execution","command":"..."}.`

// FetchResponse does a single model call and returns its raw reply.
// Prefer RunAgent for autonomous work.
func FetchResponse(prompt string) string {
	stop := tools.ShowProcess("Agent")
	data, errData := DeepLlmConfig.Chat.Completions.New(context.Background(), openai.ChatCompletionNewParams{
		Model:       modelName,
		Temperature: openai.Float(0.1),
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
type Session struct {
	messages []openai.ChatCompletionMessageParamUnion
}

// NewSession starts a conversation seeded with the system prompts once.
func NewSession() *Session {
	return &Session{
		messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(toolSystemPrompt),
			openai.SystemMessage(roleSystemPrompt),
		},
	}
}

func looksLikeDSML(s string) bool {
	return strings.Contains(s, "DSML") || strings.Contains(s, "<｜")
}

// Ask sends one user prompt, runs the tool loop, and returns the final
// plain-text answer.
func (s *Session) Ask(prompt string) string {
	s.messages = append(s.messages, openai.UserMessage(prompt))
	logEvent("user", prompt)

	emptyStreak := 0
	formatStreak := 0

	for step := 1; ; step++ {
		stop := tools.ShowProcess("Agent")
		data, errData := DeepLlmConfig.Chat.Completions.New(context.Background(), openai.ChatCompletionNewParams{
			Model:       modelName,
			Temperature: openai.Float(0.1),
			Messages:    s.messages,
		})
		stop()
		if errData != nil {
			log.Fatal(errData.Error())
		}

		reply := data.Choices[0].Message.Content
		calls := tools.ExtractToolCalls(reply)

		s.messages = append(s.messages, openai.AssistantMessage(reply))
		logEvent("agent", reply)

		// Block DSML leaks so they are never treated as a final answer.
		if len(calls) == 0 && looksLikeDSML(reply) {
			if formatStreak < maxFormatRetries {
				formatStreak++
				s.messages = append(s.messages, openai.UserMessage(dsmlRetryPrompt))
				continue
			}
			return reply
		}
		formatStreak = 0

		// No tool call -> final answer (or empty-reply nudge).
		if len(calls) == 0 {
			if strings.TrimSpace(reply) == "" && emptyStreak < maxEmptyRetries {
				emptyStreak++
				s.messages = append(s.messages, openai.UserMessage(
					"Your last reply was empty. If the task is done, reply in plain text with your findings and recommendations. Otherwise, emit the next JSON tool call."))
				continue
			}
			return reply
		}
		emptyStreak = 0

		for _, call := range calls {
			fmt.Printf("\n[step %d] %s: %s\n", step, call.Tool, describeCall(call))
			logEvent(fmt.Sprintf("tool-call:%s (step %d)", call.Tool, step), describeCall(call))

			full := tools.RunTool(call)
			fmt.Printf("--- %s response ---\n%s\n", call.Tool, full)
			logEvent("tool-result:"+call.Tool, full)

			s.messages = append(s.messages, openai.UserMessage(
				fmt.Sprintf("Tool result for %q:\n%s", call.Tool, truncate(full, maxToolOutput))))
		}
	}
}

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

func logEvent(who, msg string) {
	if err := tools.Writer(msg, who); err != nil {
		fmt.Println("log error:", err.Error())
	}
}

// RunAgent runs a single prompt in a fresh session and returns the answer.
func RunAgent(prompt string) string {
	return NewSession().Ask(prompt)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "\n...[truncated]"
}
