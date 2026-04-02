// Package main is the entry point for the dkt CLI.
package main

import (
	"os"

	"github.com/brunokazadi/dkt/cmd/dkt"
)

// version is set at build time via ldflags.
var version = "dev"

func main() {
	if err := dkt.Execute(version); err != nil {
		os.Exit(1)
	}
}
