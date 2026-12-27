package tools

import (
	"errors"
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const historyDir = "history"

var name = ""

func CheckExistFolder() error {
	info, err := os.Stat(historyDir)
	if err != nil || !info.IsDir() {
		if mkErr := os.Mkdir(historyDir, 0755); mkErr != nil {
			return errors.New("Folder can not create.")
		}
	}
	return nil
}

func CheckOrCreateFile() {
	if name != "" {
		return
	}
	if err := CheckExistFolder(); err != nil {
		log.Fatal(err)
	}
	fileName := fmt.Sprintf("%s_%d.txt", time.Now().Format("2006-01-02_15-04-05"), rand.Intn(100000))
	path := filepath.Join(historyDir, fileName)
	f, err := os.Create(path)
	if err != nil {
		fmt.Println(err.Error())
		log.Fatal(err)
	}
	defer f.Close()
	name = path
}

func Writer(conversation string, writerName string) error {
	CheckOrCreateFile()
	writer, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0666)
	if err != nil {
		fmt.Println(err.Error())
		log.Fatal(err)
	}
	defer writer.Close()
	writeableData := fmt.Sprintf("%s: %s\n___________________________________________\n", writerName, conversation)
	_, errwrite := writer.Write([]byte(writeableData))
	if errwrite != nil {
		fmt.Println(errwrite.Error())
		return errwrite
	}
	return nil
}

// Reader returns the saved notes from every run: it reads all .txt files in
// the history folder, oldest first (filenames are timestamp-prefixed, so a
// name sort is chronological), and concatenates them.
func Reader() string {
	entries, err := os.ReadDir(historyDir)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Println(err.Error())
		}
		return ""
	}

	files := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".txt") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	var b strings.Builder
	for _, f := range files {
		data, readErr := os.ReadFile(filepath.Join(historyDir, f))
		if readErr != nil {
			fmt.Println(readErr.Error())
			continue
		}
		fmt.Fprintf(&b, "=== %s ===\n%s\n", f, data)
	}
	return b.String()
}
