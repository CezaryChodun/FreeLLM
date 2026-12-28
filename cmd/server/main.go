package main

import (
	"fmt"
	"log"

	"github.com/cezarychodun/freellms/internal/app"
	"github.com/cezarychodun/freellms/internal/config"
)

func main() {
	cfg := config.GetConfig()

	a := &app.App{}
	a.Initialize(cfg)
	if err := a.Run(fmt.Sprintf(":%d", cfg.Port)); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}
