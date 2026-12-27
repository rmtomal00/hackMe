package tools

import (
	"fmt"
	"sync"
	"time"
)

// ShowProcess prints "<process> working" followed by a dot every second until
// the returned stop function is called. stop() ends the dots immediately,
// finishes the line, and waits for the printer to exit so whatever you print
// next appears cleanly on its own line. stop() is safe to call more than once.
func ShowProcess(process string) func() {
	stop := make(chan struct{})
	done := make(chan struct{})

	go func() {
		defer close(done)
		fmt.Printf("%s working", process)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				fmt.Println()
				return
			case <-ticker.C:
				fmt.Print(".")
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			<-done // wait for the spinner to print its newline and return
		})
	}
}
