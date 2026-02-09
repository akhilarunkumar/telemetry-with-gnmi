package gnmitelemetry_test

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/collector"
	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	"github.com/akhilarunkumar/gnmi-telemetry/pkg/server"
)

// waitForPort polls a TCP address until it accepts connections or the timeout expires.
func waitForPort(t *testing.T, host string, port int, timeout time.Duration) bool {
	t.Helper()
	target := net.JoinHostPort(host, strconv.Itoa(port))
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", target, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// startServer creates and starts a gNMI server on a random port, returning
// the port number and a cleanup function.
func startServer(t *testing.T) (int, context.CancelFunc) {
	t.Helper()

	// Find a free port.
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := lis.Addr().(*net.TCPAddr).Port
	lis.Close()

	serverCfg := config.DefaultServerConfig()
	serverCfg.Server.Address = "127.0.0.1"
	serverCfg.Server.Port = port
	serverCfg.Server.SamplingInterval = 50 * time.Millisecond

	srv := server.New(serverCfg)

	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		if err := srv.Start(ctx); err != nil {
			// Expected when context is cancelled during shutdown.
		}
	}()

	if !waitForPort(t, "127.0.0.1", port, 3*time.Second) {
		cancel()
		t.Fatal("server did not start in time")
	}

	// Allow the metrics collector goroutine to complete its first
	// collection cycle so the cache is populated before clients connect.
	time.Sleep(150 * time.Millisecond)

	return port, cancel
}

// TestIntegrationServerCollector starts the real gNMI server and connects
// the real collector to it, verifying end-to-end streaming telemetry flow.
func TestIntegrationServerCollector(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	port, stopServer := startServer(t)
	defer stopServer()

	// Configure the collector to connect to our server.
	collectorCfg := config.DefaultCollectorConfig()
	collectorCfg.Collector.TargetAddress = "127.0.0.1"
	collectorCfg.Collector.TargetPort = port
	collectorCfg.Collector.Subscriptions = []config.Subscription{
		{Path: "/system/cpu/utilization", Mode: "stream"},
		{Path: "/system/memory", Mode: "stream"},
		{Path: "/system/os", Mode: "stream"},
	}

	dir := t.TempDir()
	outPath := dir + "/integration-output.jsonl"
	fh, err := collector.NewFileHandler(outPath)
	if err != nil {
		t.Fatalf("NewFileHandler: %v", err)
	}

	c := collector.New(collectorCfg, fh)

	collectorCtx, collectorCancel := context.WithCancel(context.Background())
	collectorDone := make(chan error, 1)
	go func() {
		collectorDone <- c.Run(collectorCtx)
	}()

	// Let the collector receive a few rounds of streaming updates.
	time.Sleep(500 * time.Millisecond)

	// Shut down collector.
	collectorCancel()
	select {
	case err := <-collectorDone:
		if err != nil {
			t.Errorf("collector error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("collector did not shut down in time")
	}
	fh.Close()

	// Verify output.
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("output file is empty; expected collected metrics")
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 metric entries, got %d", len(lines))
	}

	type entry struct {
		Timestamp string      `json:"timestamp"`
		Path      string      `json:"path"`
		Value     interface{} `json:"value"`
	}

	pathSeen := make(map[string]bool)
	for i, line := range lines {
		var e entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("line %d: invalid JSON: %v", i, err)
		}
		if e.Timestamp == "" {
			t.Errorf("line %d: empty timestamp", i)
		}
		if e.Path == "" {
			t.Errorf("line %d: empty path", i)
		}
		pathSeen[e.Path] = true
	}

	// Verify we received metrics from each subscribed category.
	wantPrefixes := []string{"/system/cpu", "/system/memory", "/system/os"}
	for _, prefix := range wantPrefixes {
		found := false
		for path := range pathSeen {
			if strings.HasPrefix(path, prefix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing metrics with prefix %s in output", prefix)
		}
	}

	t.Logf("integration test: %d lines, %d unique paths", len(lines), len(pathSeen))
}

// TestIntegrationSubscribeOnce verifies a ONCE subscription through the
// full server stack returns data and terminates.
func TestIntegrationSubscribeOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	port, stopServer := startServer(t)
	defer stopServer()

	collectorCfg := config.DefaultCollectorConfig()
	collectorCfg.Collector.TargetAddress = "127.0.0.1"
	collectorCfg.Collector.TargetPort = port
	collectorCfg.Collector.Subscriptions = []config.Subscription{
		{Path: "/system/os", Mode: "once"},
	}

	dir := t.TempDir()
	outPath := dir + "/once-output.jsonl"
	fh, err := collector.NewFileHandler(outPath)
	if err != nil {
		t.Fatalf("NewFileHandler: %v", err)
	}

	c := collector.New(collectorCfg, fh)

	// ONCE mode: server sends data then closes. Collector retries, so
	// give it a short window then cancel.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	c.Run(ctx)
	fh.Close()

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("output file is empty for ONCE subscription")
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	hasOS := false
	for _, line := range lines {
		if strings.Contains(line, "/system/os") {
			hasOS = true
			break
		}
	}
	if !hasOS {
		t.Error("ONCE subscription output missing /system/os metrics")
	}

	t.Logf("once subscription: %d metric lines", len(lines))
}
