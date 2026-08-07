package main

import (
	"log"

	"github.com/venexene/gonsai/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatalf("failed to run app: %v", err)
	}
}
