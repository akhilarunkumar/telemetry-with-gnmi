package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// ServerConfig holds all configuration for the gNMI server.
type ServerConfig struct {
	Server  ServerSettings  `yaml:"server"`
	Metrics MetricsSettings `yaml:"metrics"`
	TLS     TLSSettings     `yaml:"tls"`
}

type ServerSettings struct {
	Address          string        `yaml:"address"`
	Port             int           `yaml:"port"`
	SamplingInterval time.Duration `yaml:"sampling_interval"`
}

type MetricsSettings struct {
	CPU     bool `yaml:"cpu"`
	Memory  bool `yaml:"memory"`
	Network bool `yaml:"network"`
	OS      bool `yaml:"os"`
}

type TLSSettings struct {
	Enabled  bool   `yaml:"enabled"`
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

// CollectorConfig holds all configuration for the gNMI collector.
type CollectorConfig struct {
	Collector CollectorSettings `yaml:"collector"`
	TLS       CollectorTLS      `yaml:"tls"`
}

type CollectorSettings struct {
	TargetAddress string         `yaml:"target_address"`
	TargetPort    int            `yaml:"target_port"`
	Subscriptions []Subscription `yaml:"subscriptions"`
	Output        OutputSettings `yaml:"output"`
}

type Subscription struct {
	Path string `yaml:"path"`
	Mode string `yaml:"mode"`
}

type OutputSettings struct {
	Format string `yaml:"format"`
	File   string `yaml:"file"`
}

type CollectorTLS struct {
	Enabled  bool   `yaml:"enabled"`
	CAFile   string `yaml:"ca_file"`
	Insecure bool   `yaml:"insecure"`
}

// DefaultServerConfig returns a ServerConfig with sensible defaults.
func DefaultServerConfig() *ServerConfig {
	return &ServerConfig{
		Server: ServerSettings{
			Address:          "0.0.0.0",
			Port:             50051,
			SamplingInterval: 100 * time.Millisecond,
		},
		Metrics: MetricsSettings{
			CPU:     true,
			Memory:  true,
			Network: true,
			OS:      true,
		},
		TLS: TLSSettings{
			Enabled: false,
		},
	}
}

// DefaultCollectorConfig returns a CollectorConfig with sensible defaults.
func DefaultCollectorConfig() *CollectorConfig {
	return &CollectorConfig{
		Collector: CollectorSettings{
			TargetAddress: "localhost",
			TargetPort:    50051,
			Subscriptions: []Subscription{
				{Path: "/system/cpu/utilization", Mode: "stream"},
				{Path: "/system/memory/used", Mode: "stream"},
				{Path: "/system/network/interfaces", Mode: "stream"},
				{Path: "/system/os/uptime", Mode: "stream"},
			},
			Output: OutputSettings{
				Format: "json",
			},
		},
		TLS: CollectorTLS{
			Enabled:  false,
			Insecure: true,
		},
	}
}

// LoadServerConfig reads a YAML file and returns a ServerConfig.
// Missing fields are filled with defaults.
func LoadServerConfig(path string) (*ServerConfig, error) {
	cfg := DefaultServerConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	if err := validateServerConfig(cfg); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return cfg, nil
}

// LoadCollectorConfig reads a YAML file and returns a CollectorConfig.
// Missing fields are filled with defaults.
func LoadCollectorConfig(path string) (*CollectorConfig, error) {
	cfg := DefaultCollectorConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	if err := validateCollectorConfig(cfg); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return cfg, nil
}

func validateServerConfig(cfg *ServerConfig) error {
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535, got %d", cfg.Server.Port)
	}
	if cfg.Server.SamplingInterval < time.Millisecond {
		return fmt.Errorf("sampling_interval must be at least 1ms, got %s", cfg.Server.SamplingInterval)
	}
	if cfg.TLS.Enabled {
		if cfg.TLS.CertFile == "" || cfg.TLS.KeyFile == "" {
			return fmt.Errorf("tls cert_file and key_file are required when tls is enabled")
		}
	}
	return nil
}

func validateCollectorConfig(cfg *CollectorConfig) error {
	if cfg.Collector.TargetPort < 1 || cfg.Collector.TargetPort > 65535 {
		return fmt.Errorf("target_port must be between 1 and 65535, got %d", cfg.Collector.TargetPort)
	}
	if cfg.Collector.TargetAddress == "" {
		return fmt.Errorf("target_address is required")
	}
	if len(cfg.Collector.Subscriptions) == 0 {
		return fmt.Errorf("at least one subscription path is required")
	}
	for i, sub := range cfg.Collector.Subscriptions {
		if sub.Path == "" {
			return fmt.Errorf("subscription %d has empty path", i)
		}
		switch sub.Mode {
		case "stream", "once", "poll":
			// valid
		default:
			return fmt.Errorf("subscription %d has invalid mode %q (must be stream, once, or poll)", i, sub.Mode)
		}
	}
	return nil
}

// ServerListenAddr returns the full address:port string for the server.
func (c *ServerConfig) ServerListenAddr() string {
	return fmt.Sprintf("%s:%d", c.Server.Address, c.Server.Port)
}

// CollectorTargetAddr returns the full address:port string for the collector target.
func (c *CollectorConfig) CollectorTargetAddr() string {
	return fmt.Sprintf("%s:%d", c.Collector.TargetAddress, c.Collector.TargetPort)
}
