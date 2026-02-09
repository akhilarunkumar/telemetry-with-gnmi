package metrics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	pb "github.com/openconfig/gnmi/proto/gnmi"
)

// pathString converts a gNMI Path to a human-readable string for assertions.
func pathString(p *pb.Path) string {
	var parts []string
	for _, e := range p.GetElem() {
		s := e.GetName()
		for k, v := range e.GetKey() {
			s += "[" + k + "=" + v + "]"
		}
		parts = append(parts, s)
	}
	return "/" + strings.Join(parts, "/")
}

// --- Helper path helpers tests ---

func TestMakePath(t *testing.T) {
	p := makePath("system", "cpu", "utilization")
	got := pathString(p)
	want := "/system/cpu/utilization"
	if got != want {
		t.Errorf("makePath: got %s, want %s", got, want)
	}
}

func TestMakePathWithKey(t *testing.T) {
	p := makePathWithKey("system", "cpu", "cores", "id", "0", "utilization")
	got := pathString(p)
	want := "/system/cpu/cores[id=0]/utilization"
	if got != want {
		t.Errorf("makePathWithKey: got %s, want %s", got, want)
	}
}

// --- CPU tests ---

func TestCollectCPU(t *testing.T) {
	updates, err := CollectCPU()
	if err != nil {
		t.Fatalf("CollectCPU: %v", err)
	}
	if len(updates) == 0 {
		t.Fatal("CollectCPU returned no updates")
	}

	// Must include overall utilization.
	found := false
	for _, u := range updates {
		if pathString(u.Path) == "/system/cpu/utilization" {
			found = true
			v := u.Val.GetDoubleVal()
			if v < 0 || v > 100 {
				t.Errorf("cpu utilization out of range: %f", v)
			}
		}
	}
	if !found {
		t.Error("missing /system/cpu/utilization update")
	}

	// Must have at least one per-core entry.
	hasCore := false
	for _, u := range updates {
		ps := pathString(u.Path)
		if strings.Contains(ps, "cores[id=") {
			hasCore = true
			break
		}
	}
	if !hasCore {
		t.Error("missing per-core CPU update")
	}

	// Must have load averages.
	hasLoad := false
	for _, u := range updates {
		if pathString(u.Path) == "/system/cpu/load-avg-1" {
			hasLoad = true
		}
	}
	if !hasLoad {
		t.Error("missing /system/cpu/load-avg-1 update")
	}
}

// --- Memory tests ---

func TestCollectMemory(t *testing.T) {
	updates, err := CollectMemory()
	if err != nil {
		t.Fatalf("CollectMemory: %v", err)
	}

	required := []string{
		"/system/memory/total",
		"/system/memory/used",
		"/system/memory/available",
		"/system/memory/used-percent",
	}

	paths := make(map[string]bool)
	for _, u := range updates {
		paths[pathString(u.Path)] = true
	}

	for _, r := range required {
		if !paths[r] {
			t.Errorf("missing required path: %s", r)
		}
	}

	// total should be > 0
	for _, u := range updates {
		if pathString(u.Path) == "/system/memory/total" {
			if u.Val.GetUintVal() == 0 {
				t.Error("memory total should be > 0")
			}
		}
	}
}

// --- Network tests ---

func TestCollectNetwork(t *testing.T) {
	updates, err := CollectNetwork()
	if err != nil {
		t.Fatalf("CollectNetwork: %v", err)
	}
	if len(updates) == 0 {
		t.Fatal("CollectNetwork returned no updates (expected at least one interface)")
	}

	// Every update should have a keyed interfaces path.
	for _, u := range updates {
		ps := pathString(u.Path)
		if !strings.Contains(ps, "interfaces[name=") {
			t.Errorf("unexpected network path without interface key: %s", ps)
		}
	}

	// Check that we get at least rx-bytes and tx-bytes for some interface.
	hasRx, hasTx := false, false
	for _, u := range updates {
		ps := pathString(u.Path)
		if strings.HasSuffix(ps, "/rx-bytes") {
			hasRx = true
		}
		if strings.HasSuffix(ps, "/tx-bytes") {
			hasTx = true
		}
	}
	if !hasRx {
		t.Error("missing rx-bytes for any interface")
	}
	if !hasTx {
		t.Error("missing tx-bytes for any interface")
	}
}

// --- OS tests ---

func TestCollectOS(t *testing.T) {
	updates, err := CollectOS()
	if err != nil {
		t.Fatalf("CollectOS: %v", err)
	}

	required := []string{
		"/system/os/uptime",
		"/system/os/hostname",
		"/system/os/version",
		"/system/os/kernel-version",
		"/system/os/platform",
	}

	paths := make(map[string]bool)
	for _, u := range updates {
		paths[pathString(u.Path)] = true
	}

	for _, r := range required {
		if !paths[r] {
			t.Errorf("missing required path: %s", r)
		}
	}

	// hostname should be non-empty
	for _, u := range updates {
		if pathString(u.Path) == "/system/os/hostname" {
			if u.Val.GetStringVal() == "" {
				t.Error("hostname should be non-empty")
			}
		}
	}
}

// --- Collector orchestrator tests ---

func TestCollectorStartStop(t *testing.T) {
	cfg := config.DefaultServerConfig()
	cfg.Server.SamplingInterval = 50 * time.Millisecond

	c := NewCollector(cfg)

	ctx := context.Background()
	go c.Start(ctx)

	// Give it time for at least one collection cycle.
	time.Sleep(150 * time.Millisecond)

	updates := c.Updates()
	if len(updates) == 0 {
		t.Error("collector cache is empty after sampling interval")
	}

	c.Stop()

	// Should still be able to read cache after stop.
	updates2 := c.Updates()
	if len(updates2) == 0 {
		t.Error("collector cache empty after stop")
	}
}

func TestCollectorSelectiveMetrics(t *testing.T) {
	cfg := config.DefaultServerConfig()
	cfg.Server.SamplingInterval = 50 * time.Millisecond
	cfg.Metrics.CPU = false
	cfg.Metrics.Network = false
	cfg.Metrics.OS = false
	// Only memory enabled.

	c := NewCollector(cfg)

	ctx := context.Background()
	go c.Start(ctx)
	time.Sleep(150 * time.Millisecond)

	updates := c.Updates()
	for _, u := range updates {
		ps := pathString(u.Path)
		if !strings.HasPrefix(ps, "/system/memory") {
			t.Errorf("unexpected non-memory path when only memory enabled: %s", ps)
		}
	}

	c.Stop()
}

// --- Typed value helper tests ---

func TestDoubleVal(t *testing.T) {
	v := doubleVal(42.5)
	if v.GetDoubleVal() != 42.5 {
		t.Errorf("doubleVal: got %f, want 42.5", v.GetDoubleVal())
	}
}

func TestUintVal(t *testing.T) {
	v := uintVal(1024)
	if v.GetUintVal() != 1024 {
		t.Errorf("uintVal: got %d, want 1024", v.GetUintVal())
	}
}

func TestStringVal(t *testing.T) {
	v := stringVal("hello")
	if v.GetStringVal() != "hello" {
		t.Errorf("stringVal: got %s, want hello", v.GetStringVal())
	}
}

func TestCollectorInterval(t *testing.T) {
	cfg := config.DefaultServerConfig()
	cfg.Server.SamplingInterval = 200 * time.Millisecond
	c := NewCollector(cfg)
	if c.Interval() != 200*time.Millisecond {
		t.Errorf("Interval: got %s, want 200ms", c.Interval())
	}
}

func TestCollectorContextCancellation(t *testing.T) {
	cfg := config.DefaultServerConfig()
	cfg.Server.SamplingInterval = 50 * time.Millisecond

	c := NewCollector(cfg)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		c.Start(ctx)
		close(done)
	}()

	// Let it collect at least one sample.
	time.Sleep(100 * time.Millisecond)

	// Cancel context should stop the collector.
	cancel()
	select {
	case <-done:
		// ok
	case <-time.After(2 * time.Second):
		t.Error("collector did not stop after context cancellation")
	}
}

func TestCollectCPUUtilizationRange(t *testing.T) {
	updates, err := CollectCPU()
	if err != nil {
		t.Fatalf("CollectCPU: %v", err)
	}
	for _, u := range updates {
		ps := pathString(u.Path)
		if strings.HasSuffix(ps, "/utilization") {
			v := u.Val.GetDoubleVal()
			if v < 0 || v > 100 {
				t.Errorf("CPU utilization out of [0,100] range at %s: %f", ps, v)
			}
		}
	}
}

func TestCollectMemoryNonZeroValues(t *testing.T) {
	updates, err := CollectMemory()
	if err != nil {
		t.Fatalf("CollectMemory: %v", err)
	}
	for _, u := range updates {
		ps := pathString(u.Path)
		if ps == "/system/memory/available" {
			if u.Val.GetUintVal() == 0 {
				t.Error("available memory should be > 0")
			}
		}
	}
}

func TestCollectOSUptimeNonZero(t *testing.T) {
	updates, err := CollectOS()
	if err != nil {
		t.Fatalf("CollectOS: %v", err)
	}
	for _, u := range updates {
		if pathString(u.Path) == "/system/os/uptime" {
			if u.Val.GetUintVal() == 0 {
				t.Error("uptime should be > 0")
			}
		}
	}
}
