package main

import (
	"os"

	"github.com/duolink/duolink/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
