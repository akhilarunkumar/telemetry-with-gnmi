package metrics

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	pb "github.com/openconfig/gnmi/proto/gnmi"
)

// Collector orchestrates periodic metric sampling across all enabled
// metric types. It caches the latest updates in a thread-safe store
// that can be read by gNMI subscription handlers.
type Collector struct {
	interval time.Duration
	enabled  config.MetricsSettings

	mu      sync.RWMutex
	cache   []*pb.Update
	cancel  context.CancelFunc
	stopped chan struct{}
}

// NewCollector creates a Collector using the given server config.
func NewCollector(cfg *config.ServerConfig) *Collector {
	return &Collector{
		interval: cfg.Server.SamplingInterval,
		enabled:  cfg.Metrics,
		stopped:  make(chan struct{}),
	}
}

// Start begins periodic metric collection. It blocks until Stop is called
// or the context is cancelled. Call it in a goroutine.
func (c *Collector) Start(ctx context.Context) {
	ctx, c.cancel = context.WithCancel(ctx)
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	defer close(c.stopped)

	// Collect once immediately so the cache is populated.
	c.collect()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.collect()
		}
	}
}

// Stop signals the collector to halt and waits for it to finish.
func (c *Collector) Stop() {
	if c.cancel != nil {
		c.cancel()
		<-c.stopped
	}
}

// Interval returns the configured sampling interval.
func (c *Collector) Interval() time.Duration {
	return c.interval
}

// Updates returns the most recently collected gNMI updates.
func (c *Collector) Updates() []*pb.Update {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*pb.Update, len(c.cache))
	copy(out, c.cache)
	return out
}

func (c *Collector) collect() {
	var all []*pb.Update

	if c.enabled.CPU {
		updates, err := CollectCPU()
		if err != nil {
			log.Printf("metrics: cpu collection error: %v", err)
		} else {
			all = append(all, updates...)
		}
	}

	if c.enabled.Memory {
		updates, err := CollectMemory()
		if err != nil {
			log.Printf("metrics: memory collection error: %v", err)
		} else {
			all = append(all, updates...)
		}
	}

	if c.enabled.Network {
		updates, err := CollectNetwork()
		if err != nil {
			log.Printf("metrics: network collection error: %v", err)
		} else {
			all = append(all, updates...)
		}
	}

	if c.enabled.OS {
		updates, err := CollectOS()
		if err != nil {
			log.Printf("metrics: os collection error: %v", err)
		} else {
			all = append(all, updates...)
		}
	}

	c.mu.Lock()
	c.cache = all
	c.mu.Unlock()
}
