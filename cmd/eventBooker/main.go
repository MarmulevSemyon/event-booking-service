package main

import (
	"log"

	"github.com/MarmulevSemyon/event-booking-service/internal/app"
	"github.com/MarmulevSemyon/event-booking-service/internal/config"
)

func main() {
	cfg, err := config.Load("config/config.yml")
	if err != nil {
		log.Fatalf("config init: %v", err)
	}

	application, err := app.New(cfg)
	if err != nil {
		log.Fatalf("app init: %v", err)
	}

	if err = application.Run(); err != nil {
		log.Fatalf("app run: %v", err)
	}
}
