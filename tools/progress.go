package tools

import (
	"fmt"
	"time"
)

func ShowProcess(process string) func() {
	status := false
	go func() {
		for {
			if status {
				return
			}
			for i := range 100 {
				if i == 0 {
					fmt.Printf("%s working", process)
				} else {
					fmt.Print(".")
				}
				time.Sleep(time.Millisecond * 1000)
			}
			fmt.Print("\n")
		}
	}()
	return func() {
		fmt.Println("")
		status = true
	}
}
