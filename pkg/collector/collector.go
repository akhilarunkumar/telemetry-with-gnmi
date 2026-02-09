package collector

import (
	"context"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	pb "github.com/openconfig/gnmi/proto/gnmi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	defaultRetryInterval = 5 * time.Second
	defaultDialTimeout   = 10 * time.Second
)

// Collector connects to a gNMI server, subscribes to telemetry paths,
// and writes received metrics to an output handler.
type Collector struct {
	cfg     *config.CollectorConfig
	output  OutputHandler
	retryIn time.Duration
}

// New creates a Collector from the given configuration and output handler.
func New(cfg *config.CollectorConfig, output OutputHandler) *Collector {
	return &Collector{
		cfg:     cfg,
		output:  output,
		retryIn: defaultRetryInterval,
	}
}

// Run connects to the gNMI server and processes subscriptions.
// It reconnects on failure until ctx is cancelled.
func (c *Collector) Run(ctx context.Context) error {
	for {
		err := c.runOnce(ctx)
		if ctx.Err() != nil {
			return nil // context cancelled, clean shutdown
		}
		log.Printf("collector: connection lost: %v; retrying in %s", err, c.retryIn)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(c.retryIn):
		}
	}
}

// runOnce performs a single connect → subscribe → read loop.
func (c *Collector) runOnce(ctx context.Context) error {
	target := c.cfg.CollectorTargetAddr()
	log.Printf("collector: connecting to %s", target)

	dialCtx, dialCancel := context.WithTimeout(ctx, defaultDialTimeout)
	defer dialCancel()

	opts := []grpc.DialOption{
		grpc.WithBlock(),
	}
	if !c.cfg.TLS.Enabled {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.DialContext(dialCtx, target, opts...)
	if err != nil {
		return fmt.Errorf("dial %s: %w", target, err)
	}
	defer conn.Close()

	client := pb.NewGNMIClient(conn)
	log.Printf("collector: connected to %s", target)

	return c.subscribe(ctx, client)
}

// subscribe opens a Subscribe stream and reads responses until error or cancellation.
func (c *Collector) subscribe(ctx context.Context, client pb.GNMIClient) error {
	stream, err := client.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("subscribe rpc: %w", err)
	}

	// Build subscription request from config.
	req := c.buildSubscribeRequest()
	if err := stream.Send(req); err != nil {
		return fmt.Errorf("send subscribe request: %w", err)
	}

	log.Printf("collector: subscribed to %d paths", len(c.cfg.Collector.Subscriptions))

	// Read responses.
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			return fmt.Errorf("server closed stream")
		}
		if err != nil {
			return fmt.Errorf("recv: %w", err)
		}

		if resp.GetSyncResponse() {
			log.Println("collector: sync response received")
			continue
		}

		if err := c.output.Handle(resp); err != nil {
			log.Printf("collector: output error: %v", err)
		}
	}
}

// buildSubscribeRequest creates a gNMI SubscribeRequest from the collector config.
func (c *Collector) buildSubscribeRequest() *pb.SubscribeRequest {
	var subs []*pb.Subscription
	for _, s := range c.cfg.Collector.Subscriptions {
		subs = append(subs, &pb.Subscription{
			Path: parsePath(s.Path),
		})
	}

	// Use the mode from the first subscription (or default to STREAM).
	mode := pb.SubscriptionList_STREAM
	if len(c.cfg.Collector.Subscriptions) > 0 {
		switch c.cfg.Collector.Subscriptions[0].Mode {
		case "once":
			mode = pb.SubscriptionList_ONCE
		case "poll":
			mode = pb.SubscriptionList_POLL
		}
	}

	return &pb.SubscribeRequest{
		Request: &pb.SubscribeRequest_Subscribe{
			Subscribe: &pb.SubscriptionList{
				Subscription: subs,
				Mode:         mode,
			},
		},
	}
}

// parsePath converts a slash-separated path string to a gNMI Path.
// Example: "/system/cpu/utilization" → Path{Elem: [{Name: "system"}, ...]}
func parsePath(s string) *pb.Path {
	// Strip leading slash.
	if len(s) > 0 && s[0] == '/' {
		s = s[1:]
	}
	if s == "" {
		return &pb.Path{}
	}

	var elems []*pb.PathElem
	for _, part := range splitPath(s) {
		name, keys := parsePathElem(part)
		elems = append(elems, &pb.PathElem{Name: name, Key: keys})
	}
	return &pb.Path{Elem: elems}
}

// splitPath splits on '/' but respects brackets (for keys like interfaces[name=en0]).
func splitPath(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
		case '/':
			if depth == 0 {
				if i > start {
					parts = append(parts, s[start:i])
				}
				start = i + 1
			}
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

// parsePathElem extracts name and optional key=value pairs from "name[k=v]".
func parsePathElem(elem string) (string, map[string]string) {
	idx := indexOf(elem, '[')
	if idx < 0 {
		return elem, nil
	}
	name := elem[:idx]
	keys := make(map[string]string)
	rest := elem[idx:]
	for len(rest) > 0 {
		if rest[0] != '[' {
			break
		}
		end := indexOf(rest, ']')
		if end < 0 {
			break
		}
		kv := rest[1:end]
		eq := indexOf(kv, '=')
		if eq >= 0 {
			keys[kv[:eq]] = kv[eq+1:]
		}
		rest = rest[end+1:]
	}
	return name, keys
}

func indexOf(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// Close shuts down the output handler.
func (c *Collector) Close() error {
	return c.output.Close()
}
