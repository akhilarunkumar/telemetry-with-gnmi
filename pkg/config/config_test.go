package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultServerConfig(t *testing.T) {
	cfg := DefaultServerConfig()

	if cfg.Server.Port != 50051 {
		t.Errorf("expected default port 50051, got %d", cfg.Server.Port)
	}
	if cfg.Server.SamplingInterval != 100*time.Millisecond {
		t.Errorf("expected default sampling 100ms, got %s", cfg.Server.SamplingInterval)
	}
	if !cfg.Metrics.CPU || !cfg.Metrics.Memory || !cfg.Metrics.Network || !cfg.Metrics.OS {
		t.Error("expected all metrics enabled by default")
	}
	if cfg.TLS.Enabled {
		t.Error("expected TLS disabled by default")
	}
}

func TestDefaultCollectorConfig(t *testing.T) {
	cfg := DefaultCollectorConfig()

	if cfg.Collector.TargetAddress != "localhost" {
		t.Errorf("expected default target localhost, got %s", cfg.Collector.TargetAddress)
	}
	if cfg.Collector.TargetPort != 50051 {
		t.Errorf("expected default target port 50051, got %d", cfg.Collector.TargetPort)
	}
	if len(cfg.Collector.Subscriptions) == 0 {
		t.Error("expected default subscriptions to be non-empty")
	}
	if cfg.Collector.Output.Format != "json" {
		t.Errorf("expected default output format json, got %s", cfg.Collector.Output.Format)
	}
}

func TestLoadServerConfig(t *testing.T) {
	yaml := `
server:
  address: "127.0.0.1"
  port: 9090
  sampling_interval: 500ms
metrics:
  cpu: true
  memory: false
  network: true
  os: false
tls:
  enabled: false
`
	path := writeTemp(t, "server-*.yaml", yaml)
	cfg, err := LoadServerConfig(path)
	if err != nil {
		t.Fatalf("LoadServerConfig: %v", err)
	}

	if cfg.Server.Address != "127.0.0.1" {
		t.Errorf("address: got %s, want 127.0.0.1", cfg.Server.Address)
	}
	if cfg.Server.Port != 9090 {
		t.Errorf("port: got %d, want 9090", cfg.Server.Port)
	}
	if cfg.Server.SamplingInterval != 500*time.Millisecond {
		t.Errorf("sampling_interval: got %s, want 500ms", cfg.Server.SamplingInterval)
	}
	if cfg.Metrics.Memory {
		t.Error("expected memory metric disabled")
	}
	if cfg.Metrics.OS {
		t.Error("expected os metric disabled")
	}
}

func TestLoadServerConfigDefaults(t *testing.T) {
	// An empty YAML should keep all defaults.
	path := writeTemp(t, "empty-*.yaml", "{}")
	cfg, err := LoadServerConfig(path)
	if err != nil {
		t.Fatalf("LoadServerConfig: %v", err)
	}
	if cfg.Server.Port != 50051 {
		t.Errorf("expected default port 50051, got %d", cfg.Server.Port)
	}
	if cfg.Server.SamplingInterval != 100*time.Millisecond {
		t.Errorf("expected default sampling 100ms, got %s", cfg.Server.SamplingInterval)
	}
}

func TestLoadCollectorConfig(t *testing.T) {
	yaml := `
collector:
  target_address: "10.0.0.1"
  target_port: 8080
  subscriptions:
    - path: "/system/cpu/utilization"
      mode: "once"
  output:
    format: "json"
    file: "/tmp/out.jsonl"
tls:
  enabled: false
  insecure: true
`
	path := writeTemp(t, "collector-*.yaml", yaml)
	cfg, err := LoadCollectorConfig(path)
	if err != nil {
		t.Fatalf("LoadCollectorConfig: %v", err)
	}

	if cfg.Collector.TargetAddress != "10.0.0.1" {
		t.Errorf("target_address: got %s, want 10.0.0.1", cfg.Collector.TargetAddress)
	}
	if cfg.Collector.TargetPort != 8080 {
		t.Errorf("target_port: got %d, want 8080", cfg.Collector.TargetPort)
	}
	if len(cfg.Collector.Subscriptions) != 1 {
		t.Fatalf("subscriptions: got %d, want 1", len(cfg.Collector.Subscriptions))
	}
	if cfg.Collector.Subscriptions[0].Mode != "once" {
		t.Errorf("subscription mode: got %s, want once", cfg.Collector.Subscriptions[0].Mode)
	}
	if cfg.Collector.Output.File != "/tmp/out.jsonl" {
		t.Errorf("output file: got %s, want /tmp/out.jsonl", cfg.Collector.Output.File)
	}
}

func TestServerConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*ServerConfig)
		wantErr bool
	}{
		{
			name:    "valid defaults",
			mutate:  func(c *ServerConfig) {},
			wantErr: false,
		},
		{
			name:    "invalid port zero",
			mutate:  func(c *ServerConfig) { c.Server.Port = 0 },
			wantErr: true,
		},
		{
			name:    "invalid port too high",
			mutate:  func(c *ServerConfig) { c.Server.Port = 70000 },
			wantErr: true,
		},
		{
			name:    "sampling too low",
			mutate:  func(c *ServerConfig) { c.Server.SamplingInterval = 100 * time.Microsecond },
			wantErr: true,
		},
		{
			name:    "tls enabled without cert",
			mutate:  func(c *ServerConfig) { c.TLS.Enabled = true },
			wantErr: true,
		},
		{
			name: "tls enabled with cert",
			mutate: func(c *ServerConfig) {
				c.TLS.Enabled = true
				c.TLS.CertFile = "/cert.pem"
				c.TLS.KeyFile = "/key.pem"
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultServerConfig()
			tt.mutate(cfg)
			err := validateServerConfig(cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateServerConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCollectorConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*CollectorConfig)
		wantErr bool
	}{
		{
			name:    "valid defaults",
			mutate:  func(c *CollectorConfig) {},
			wantErr: false,
		},
		{
			name:    "empty target address",
			mutate:  func(c *CollectorConfig) { c.Collector.TargetAddress = "" },
			wantErr: true,
		},
		{
			name:    "invalid port",
			mutate:  func(c *CollectorConfig) { c.Collector.TargetPort = 0 },
			wantErr: true,
		},
		{
			name:    "no subscriptions",
			mutate:  func(c *CollectorConfig) { c.Collector.Subscriptions = nil },
			wantErr: true,
		},
		{
			name: "invalid subscription mode",
			mutate: func(c *CollectorConfig) {
				c.Collector.Subscriptions = []Subscription{{Path: "/foo", Mode: "bad"}}
			},
			wantErr: true,
		},
		{
			name: "empty subscription path",
			mutate: func(c *CollectorConfig) {
				c.Collector.Subscriptions = []Subscription{{Path: "", Mode: "stream"}}
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultCollectorConfig()
			tt.mutate(cfg)
			err := validateCollectorConfig(cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateCollectorConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestServerListenAddr(t *testing.T) {
	cfg := DefaultServerConfig()
	want := "0.0.0.0:50051"
	if got := cfg.ServerListenAddr(); got != want {
		t.Errorf("ServerListenAddr() = %s, want %s", got, want)
	}
}

func TestCollectorTargetAddr(t *testing.T) {
	cfg := DefaultCollectorConfig()
	want := "localhost:50051"
	if got := cfg.CollectorTargetAddr(); got != want {
		t.Errorf("CollectorTargetAddr() = %s, want %s", got, want)
	}
}

func TestLoadServerConfigFileNotFound(t *testing.T) {
	_, err := LoadServerConfig("/nonexistent/path.yaml")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestLoadServerConfigInvalidYAML(t *testing.T) {
	path := writeTemp(t, "bad-*.yaml", "{{{{invalid yaml")
	_, err := LoadServerConfig(path)
	if err == nil {
		t.Error("expected error for invalid YAML")
	}
}

func TestLoadActualServerYAML(t *testing.T) {
	// Test loading the actual configs/server.yaml from the project.
	cfg, err := LoadServerConfig(filepath.Join("..", "..", "configs", "server.yaml"))
	if err != nil {
		t.Fatalf("failed to load configs/server.yaml: %v", err)
	}
	if cfg.Server.Port != 50051 {
		t.Errorf("expected port 50051, got %d", cfg.Server.Port)
	}
	if cfg.Server.SamplingInterval != 100*time.Millisecond {
		t.Errorf("expected sampling 100ms, got %s", cfg.Server.SamplingInterval)
	}
}

func TestLoadActualCollectorYAML(t *testing.T) {
	cfg, err := LoadCollectorConfig(filepath.Join("..", "..", "configs", "collector.yaml"))
	if err != nil {
		t.Fatalf("failed to load configs/collector.yaml: %v", err)
	}
	if cfg.CollectorTargetAddr() != "localhost:50051" {
		t.Errorf("expected target localhost:50051, got %s", cfg.CollectorTargetAddr())
	}
}

func TestLoadCollectorConfigFileNotFound(t *testing.T) {
	_, err := LoadCollectorConfig("/nonexistent/path.yaml")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestLoadCollectorConfigInvalidYAML(t *testing.T) {
	path := writeTemp(t, "bad-collector-*.yaml", "{{{{invalid yaml")
	_, err := LoadCollectorConfig(path)
	if err == nil {
		t.Error("expected error for invalid YAML")
	}
}

func TestLoadServerConfigInvalidValues(t *testing.T) {
	// YAML that parses but fails validation (port out of range).
	yaml := `
server:
  port: 99999
`
	path := writeTemp(t, "badport-*.yaml", yaml)
	_, err := LoadServerConfig(path)
	if err == nil {
		t.Error("expected validation error for port 99999")
	}
}

func TestLoadCollectorConfigInvalidValues(t *testing.T) {
	// Empty subscriptions should fail validation.
	yaml := `
collector:
  target_address: "localhost"
  target_port: 50051
  subscriptions: []
`
	path := writeTemp(t, "badcollector-*.yaml", yaml)
	_, err := LoadCollectorConfig(path)
	if err == nil {
		t.Error("expected validation error for empty subscriptions")
	}
}

func TestServerListenAddrCustom(t *testing.T) {
	cfg := DefaultServerConfig()
	cfg.Server.Address = "10.0.0.1"
	cfg.Server.Port = 8080
	want := "10.0.0.1:8080"
	if got := cfg.ServerListenAddr(); got != want {
		t.Errorf("ServerListenAddr() = %s, want %s", got, want)
	}
}

func TestCollectorTargetAddrCustom(t *testing.T) {
	cfg := DefaultCollectorConfig()
	cfg.Collector.TargetAddress = "192.168.1.1"
	cfg.Collector.TargetPort = 9090
	want := "192.168.1.1:9090"
	if got := cfg.CollectorTargetAddr(); got != want {
		t.Errorf("CollectorTargetAddr() = %s, want %s", got, want)
	}
}

func writeTemp(t *testing.T, pattern, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, pattern)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}
