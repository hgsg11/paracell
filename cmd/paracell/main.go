package main

import (
	"context"
	"os"

	"github.com/hgsg11/paracell/internal/app"
)

func main() {
	os.Exit(app.Run(context.Background(), os.Args[1:]))
}
