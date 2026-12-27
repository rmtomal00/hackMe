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
	list := tools.GetDataFromOnline("nginx vulnerability")
	data := tools.GetDataFromUrl(list[0].Link)
	fmt.Println(list[0].Link, data)
	//for {
	//	da := agent.FetchResponse("check the all vulnerability of my ip camera which is 192.168.68.202. and if make an attack and hack my system so that i can prevent future attack")
	//	tools.ExtractCmdExecution(da)
	//}
}
