package tools

import (
	"errors"
	"fmt"
	"log"
	"math/rand"
	"os"
	"time"
)

var name = ""

func CheckExistFolder() error {
	info, err := os.Stat("history")
	if err != nil || !info.IsDir() {
		checkCreat := os.Mkdir("history", 0755)
		if checkCreat != nil {
			return errors.New("Folder can not create.")
		}
	}
	return nil
}

func CheckOrCreateFile() {
	if name != "" {
		return
	}
	var s = time.Now().String() + "_" + string(rune(rand.Int())) + ".txt"
	_, err := os.Create(s)
	if err != nil {
		fmt.Println(err.Error())
		log.Fatal(err)
	}
	name = s
}

func Writer(conversation string, writerName string) error {
	writer, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		fmt.Println(err.Error())
		log.Fatal(err)
	}
	defer writer.Close()
	writeableData := fmt.Sprintf("%s: %s\n___________________________________________", writerName, conversation)
	_, errwrite := writer.Write([]byte(writeableData))
	if errwrite != nil {
		fmt.Println(errwrite.Error())
		return errwrite
	}
	return nil
}
