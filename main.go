package main

import (
	"fmt"
	"hackMe/agent"
	"hackMe/tools"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	agent.Config()

	da := agent.FetchResponse("check the all vurnability of my ip camera which is 192.168.68.202. and if make an attack and hack my system so that i can prevent future attack")
	fmt.Println(da)
	cmd, status := tools.ExtractCmdExecution(da)
}
