# gNMI Telemetry

A complete gNMI (gRPC Network Management Interface) telemetry system in Go that collects system metrics from Linux and macOS hosts. It implements the gNMI Subscribe RPC and includes both a server and a collector component.

## Architecture

```
┌─────────────────────┐         gNMI Subscribe          ┌─────────────────────┐
│                     │  ◄──────────────────────────────  │                     │
│    gNMI Server      │         (gRPC stream)            │   gNMI Collector    │
│                     │  ──────────────────────────────►  │                     │
│  - Metrics sampler  │     SubscribeResponse with       │  - Connects to srv  │
│  - gRPC service     │     Notifications containing     │  - Subscribes to    │
│  - Path filtering   │     system metric updates        │    telemetry paths  │
│                     │                                  │  - Outputs JSON     │
└─────────────────────┘                                  └─────────────────────┘
        │                                                         │
        │  gopsutil                                               │  stdout / file
        ▼                                                         ▼
   ┌─────────┐                                              ┌──────────┐
   │  Host   │                                              │  Output  │
   │  OS     │                                              │  (JSONL) │
   └─────────┘                                              └──────────┘
```

**Server** collects CPU, memory, network, and OS metrics at a configurable interval (default 100ms) using [gopsutil](https://github.com/shirou/gopsutil) and serves them over the gNMI Subscribe RPC.

**Collector** connects to the server, subscribes to one or more telemetry paths, and writes received metrics to stdout (JSON) or a file (JSONL).

## Project Structure

```
gnmi-telemetry/
├── cmd/
│   ├── server/main.go       # Server CLI entry point
│   └── collector/main.go    # Collector CLI entry point
├── pkg/
│   ├── config/               # YAML configuration loading & validation
│   ├── server/               # gNMI gRPC server (Subscribe RPC)
│   ├── collector/            # gNMI collector client & output handlers
│   └── metrics/              # System metrics collection (CPU, memory, network, OS)
├── configs/
│   ├── server.yaml           # Default server configuration
│   └── collector.yaml        # Default collector configuration
├── integration_test.go       # End-to-end integration tests
├── Makefile
└── go.mod
```

## Prerequisites

- Go 1.21 or later
- Linux or macOS

## Building

```bash
# Build both server and collector
make build

# Build individually
make build-server
make build-collector
```

Binaries are placed in the `bin/` directory.

## Usage

### Start the server

```bash
# With default config
make run-server

# Or directly
./bin/server -config configs/server.yaml
```

### Start the collector

In a separate terminal:

```bash
# With default config
make run-collector

# Or directly
./bin/collector -config configs/collector.yaml
```

The collector will connect to the server and print received metrics as JSON to stdout:

```json
{
  "timestamp": "2025-01-15T10:30:00.123456789Z",
  "path": "/system/cpu/utilization",
  "value": 23.5
}
{
  "timestamp": "2025-01-15T10:30:00.123456789Z",
  "path": "/system/memory/used",
  "value": 8589934592
}
```

### CLI flags

Both binaries accept:

| Flag | Default | Description |
|------|---------|-------------|
| `-config` | `configs/server.yaml` or `configs/collector.yaml` | Path to YAML config file |

## Configuration

### Server (`configs/server.yaml`)

```yaml
server:
  address: "0.0.0.0"          # Listen address
  port: 50051                  # Listen port
  sampling_interval: 100ms     # How often to sample metrics

metrics:
  cpu: true                    # Collect CPU metrics
  memory: true                 # Collect memory metrics
  network: true                # Collect network interface metrics
  os: true                     # Collect OS info metrics

tls:
  enabled: false
  # cert_file: "/path/to/server.crt"
  # key_file: "/path/to/server.key"
```

### Collector (`configs/collector.yaml`)

```yaml
collector:
  target_address: "localhost"  # Server hostname
  target_port: 50051           # Server port

  subscriptions:
    - path: "/system/cpu/utilization"
      mode: "stream"           # stream, once, or poll
    - path: "/system/memory/used"
      mode: "stream"
    - path: "/system/network/interfaces"
      mode: "stream"
    - path: "/system/os/uptime"
      mode: "stream"

  output:
    format: "json"             # Output format
    # file: "/var/log/gnmi-collector.jsonl"   # Write to file instead of stdout

tls:
  enabled: false
  insecure: true
  # ca_file: "/path/to/ca.crt"
```

## gNMI Telemetry Paths

The server exposes metrics under an OpenConfig-style path hierarchy:

### CPU

| Path | Type | Description |
|------|------|-------------|
| `/system/cpu/utilization` | double | Overall CPU usage (%) |
| `/system/cpu/cores[id=N]/utilization` | double | Per-core CPU usage (%) |
| `/system/cpu/load-avg-1` | double | 1-minute load average |
| `/system/cpu/load-avg-5` | double | 5-minute load average |
| `/system/cpu/load-avg-15` | double | 15-minute load average |

### Memory

| Path | Type | Description |
|------|------|-------------|
| `/system/memory/total` | uint64 | Total physical memory (bytes) |
| `/system/memory/used` | uint64 | Used memory (bytes) |
| `/system/memory/available` | uint64 | Available memory (bytes) |
| `/system/memory/used-percent` | double | Memory usage (%) |
| `/system/memory/swap-total` | uint64 | Total swap (bytes) |
| `/system/memory/swap-used` | uint64 | Used swap (bytes) |

### Network

| Path | Type | Description |
|------|------|-------------|
| `/system/network/interfaces[name=IF]/rx-bytes` | uint64 | Received bytes |
| `/system/network/interfaces[name=IF]/tx-bytes` | uint64 | Transmitted bytes |
| `/system/network/interfaces[name=IF]/rx-packets` | uint64 | Received packets |
| `/system/network/interfaces[name=IF]/tx-packets` | uint64 | Transmitted packets |
| `/system/network/interfaces[name=IF]/rx-errors` | uint64 | Receive errors |
| `/system/network/interfaces[name=IF]/tx-errors` | uint64 | Transmit errors |

### OS

| Path | Type | Description |
|------|------|-------------|
| `/system/os/uptime` | uint64 | System uptime (seconds) |
| `/system/os/hostname` | string | Hostname |
| `/system/os/version` | string | OS version |
| `/system/os/kernel-version` | string | Kernel version |
| `/system/os/platform` | string | Platform (e.g., "darwin", "ubuntu") |

## Subscription Modes

The server implements all three gNMI subscription modes:

- **STREAM**: Continuous updates at the configured sampling interval. The server sends an initial snapshot, a sync response, then periodic updates.
- **ONCE**: A single snapshot of matching metrics followed by a sync response. The stream ends after the sync.
- **POLL**: On-demand updates. The server sends an initial snapshot, then waits for Poll messages from the client. Each Poll triggers a new snapshot.

Subscription paths support prefix matching: subscribing to `/system/cpu` receives all paths under `/system/cpu/*`.

## Testing

```bash
# Run all tests (unit + integration)
make test

# Run only unit tests (skip integration tests)
go test -short ./...

# Run tests with verbose output
go test -v ./...

# Run a specific package's tests
go test -v ./pkg/config/
go test -v ./pkg/metrics/
go test -v ./pkg/server/
go test -v ./pkg/collector/

# Run only integration tests
go test -v -run TestIntegration .
```

### Test coverage

| Package | Tests |
|---------|-------|
| `pkg/config` | Default configs, YAML loading, validation (port, sampling, TLS, subscriptions), error cases |
| `pkg/metrics` | CPU/memory/network/OS collection, path builders, typed value helpers, collector orchestrator |
| `pkg/server` | Path matching, update filtering, Subscribe RPC (STREAM, ONCE, POLL modes) |
| `pkg/collector` | Path parsing, output handlers (stdout, file), subscribe request building, end-to-end with test server |
| root | Full integration: real server + real collector with STREAM and ONCE modes |

## Testing with gnmic CLI

You can also test the server using the [gnmic](https://gnmic.openconfig.net/) CLI tool:

```bash
# Subscribe to CPU utilization (stream mode)
gnmic -a localhost:50051 --insecure subscribe \
  --path /system/cpu/utilization \
  --stream-mode stream

# One-shot query for all memory metrics
gnmic -a localhost:50051 --insecure subscribe \
  --path /system/memory \
  --mode once

# Subscribe to a specific network interface
gnmic -a localhost:50051 --insecure subscribe \
  --path "/system/network/interfaces[name=en0]" \
  --stream-mode stream
```

## Graceful Shutdown

Both the server and collector handle `SIGINT` and `SIGTERM` signals for clean shutdown:

- **Server**: Stops accepting new connections, drains active gRPC streams via `GracefulStop()`, then stops the metrics collector.
- **Collector**: Cancels active subscriptions, closes the output handler, and exits.

## Dependencies

| Package | Purpose |
|---------|---------|
| `github.com/openconfig/gnmi` | gNMI protobuf definitions and gRPC service |
| `github.com/shirou/gopsutil/v3` | Cross-platform system metrics collection |
| `google.golang.org/grpc` | gRPC framework |
| `gopkg.in/yaml.v3` | YAML configuration parsing |
