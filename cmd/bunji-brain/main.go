// Command bunji-brain makes the brain (.bto) of a web system in one run. It keeps nothing and installs nothing.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "bunji-brain:", err)
		os.Exit(1)
	}
}
