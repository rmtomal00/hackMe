package agent

import (
	"context"
	"hackMe/tools"
	"log"

	"github.com/openai/openai-go"
)

func GetResponse(prompt string) string {
	return ""
}

func FetchResponse(prompt string) string {
	stop := tools.ShowProcess("Agent")
	data, errData := DeepLlmConfig.Chat.Completions.New(context.Background(), openai.ChatCompletionNewParams{
		Model: "deepseek/deepseek-v4.1-flash-1214",
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(`You have access to a tool named "cmd_execution" that runs shell commands with root privileges.

			Rules:
			1. Non-interactive only: You cannot respond to interactive prompts (e.g., [Y/n] or passwords) after a command starts. Always pass non-interactive flags such as "-y"", "--yes"", or "DEBIAN_FRONTEND=noninteractive".
			- Bad: "sudo apt install vim"
			- Good: "DEBIAN_FRONTEND=noninteractive apt-get install -y vim"
			2. Tool call format: When you need to execute a command, respond ONLY with a valid JSON object in this exact format:
			{"tool": "cmd_execution", "command": "<your shell command>"}
			3. One command per call: Chain dependent commands with "&&" if needed, and keep output concise.
			4. Safety: Do not run destructive commands outside the test environment.`),
			openai.SystemMessage("I am penetration tester. I am trying to hack my server so that none a attacker can access my system. Your role is help me to do this task"),
			openai.UserMessage(prompt),
		},
	})
	stop()
	if errData != nil {
		log.Fatal(errData.Error())
	}
	return data.Choices[0].Message.Content
}
