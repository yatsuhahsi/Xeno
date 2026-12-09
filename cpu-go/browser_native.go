//go:build !js

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--browser-lines" {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 4096), 1024*1024)
		for scanner.Scan() {
			fmt.Println(browserJSON(scanner.Text()))
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--browser-json" {
		b, _ := io.ReadAll(os.Stdin)
		fmt.Println(browserJSON(string(b)))
		return
	}
	simulatorMain()
}
