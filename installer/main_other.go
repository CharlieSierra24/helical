//go:build !windows

package main

import (
	"fmt"
	"os"
)

// The real installer is for Windows; other systems use the .deb / install.sh / macOS packages instead.
func newPlatform() platform { return nil }

func main() {
	fmt.Fprintln(os.Stderr, "This installer is for Windows. On Linux use the .deb or install.sh, on macOS the .command file.")
	os.Exit(2)
}
