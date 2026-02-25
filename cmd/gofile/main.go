package main

import (
	"os"

	"github.com/fdkevin0/gofile/cmd/gofile/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
