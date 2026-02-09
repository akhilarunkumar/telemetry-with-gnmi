package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/collector"
	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
)

func main() {
	configPath := flag.String("config", "configs/collector.yaml", "path to collector configuration file")
	flag.Parse()

	cfg, err := config.LoadCollectorConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	log.Printf("loaded config from %s (target: %s)", *configPath, cfg.CollectorTargetAddr())

	// Create output handler based on config.
	output, err := collector.NewOutputHandler(os.Stdout, cfg.Collector.Output.Format, cfg.Collector.Output.File)
	if err != nil {
		log.Fatalf("failed to create output handler: %v", err)
	}
	defer output.Close()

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

	c := collector.New(cfg, output)
	if err := c.Run(ctx); err != nil {
		log.Fatalf("collector error: %v", err)
	}

	log.Println("collector stopped")
}
