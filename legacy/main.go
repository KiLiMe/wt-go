// Command vivaterm is a terminal emulator: a window of tabs, each a shell.
package main

import (
	"log"

	"vivaterm/legacy/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
