package main

import (
	"bufio"
	"fmt"
	"hackMe/agent"
	"hackMe/tools"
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
		if tools.NeedsElevation() {
			fmt.Println("Note: not running as Administrator; commands that need admin rights will fail.")
		}
		prompt := strings.Join(os.Args[1:], " ")
		runOnce(session, prompt)
		return
	}

	reader := bufio.NewReader(os.Stdin)

	// On Windows, offer to restart as Administrator through the UAC prompt.
	if tools.NeedsElevation() {
		fmt.Print("Not running as Administrator. Restart as Administrator? [y/N] ")
		line, _ := reader.ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a == "y" || a == "yes" {
			err := tools.RelaunchElevated()
			if err == nil {
				fmt.Println("hackMe is continuing in the new Administrator window.")
				return
			}
			fmt.Println("Could not get Administrator rights, continuing without them:", err)
		}
	}

	// Otherwise read prompts interactively from the terminal. The agent
	// remembers earlier prompts and answers within this session.
	fmt.Println("hackMe agent - type a prompt and press Enter. Type 'exit' or 'quit' to leave.")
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
