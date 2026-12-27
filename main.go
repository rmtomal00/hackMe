package main

import (
	"bufio"
	"fmt"
	"hackMe/agent"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	agent.Config()

	// One session keeps conversation context across prompts.
	session := agent.NewSession()

	// If a prompt is passed as command-line arguments, run it once and exit.
	//   go run . "check my camera at 192.168.68.202 for vulnerabilities"
	if len(os.Args) > 1 {
		prompt := strings.Join(os.Args[1:], " ")
		runOnce(session, prompt)
		return
	}

	// Otherwise read prompts interactively from the terminal. The agent
	// remembers earlier prompts and answers within this session.
	fmt.Println("hackMe agent - type a prompt and press Enter. Type 'exit' or 'quit' to leave.")
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("\n> ")
		line, err := reader.ReadString('\n')
		if err != nil { // EOF (Ctrl-D) or read error
			fmt.Println()
			return
		}
		prompt := strings.TrimSpace(line)
		if prompt == "" {
			continue
		}
		if prompt == "exit" || prompt == "quit" {
			return
		}
		runOnce(session, prompt)
	}
}

func runOnce(session *agent.Session, prompt string) {
	answer := session.Ask(prompt)
	fmt.Println("\n=== FINAL ANSWER ===")
	fmt.Println(answer)
}
