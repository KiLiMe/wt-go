// Command vivaterm is a terminal emulator: a window of tabs, each a shell.
package main

import (
	"os"

	"vivaterm/internal/desktop"
)

func main() { os.Exit(desktop.Run()) }
