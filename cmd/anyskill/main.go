package main

import (
	"os"

	"github.com/anysoft/anyskill/internal/app"
)

func main() {
	os.Exit(app.Run(app.RunConfig{Args: os.Args[1:]}))
}
