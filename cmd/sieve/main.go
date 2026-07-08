package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: sieve <scan|plan|clean|report|history|protect|allow|rules|doctor>")
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "sieve: command %q is not implemented yet\n", os.Args[1])
	os.Exit(2)
}
