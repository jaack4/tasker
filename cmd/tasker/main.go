package main

import (
	"os"

	"github.com/jaack4/tasker/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
