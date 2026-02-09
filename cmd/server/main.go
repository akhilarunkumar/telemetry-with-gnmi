package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	"github.com/akhilarunkumar/gnmi-telemetry/pkg/server"
)

func main() {
	configPath := flag.String("config", "configs/server.yaml", "path to server configuration file")
	flag.Parse()

	cfg, err := config.LoadServerConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	log.Printf("loaded config from %s (sampling interval: %s)", *configPath, cfg.Server.SamplingInterval)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Listen for OS signals for graceful shutdown.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("received signal %s, shutting down", sig)
		cancel()
	}()

	srv := server.New(cfg)
	if err := srv.Start(ctx); err != nil {
		log.Fatalf("server error: %v", err)
	}

	log.Println("server stopped")
}
