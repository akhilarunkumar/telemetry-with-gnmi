# gNMI Telemetry Stack Implementation

## Project Overview
Build a complete gNMI (gRPC Network Management Interface) telemetry system in Go that collects system metrics (CPU, memory, network, OS stats) from Linux and macOS hosts, implements gNMI Subscribe RPC, and includes both server and collector components.

## Project Structure
```
gnmi-telemetry/
├── cmd/
│   ├── server/          # gNMI server executable
│   └── collector/       # gNMI collector executable
├── pkg/
│   ├── server/          # gNMI server implementation
│   ├── collector/       # Collector implementation using gnmic
│   ├── metrics/         # System metrics collection (CPU, memory, network, OS)
│   ├── config/          # Configuration handling
│   └── gnmi/            # gNMI protocol helpers
├── configs/
│   ├── server.yaml      # Server configuration
│   └── collector.yaml   # Collector configuration
├── proto/               # gNMI protobuf definitions
├── go.mod
├── go.sum
├── README.md
└── Makefile
```

## Requirements

### Core Functionality
1. **gNMI Server**:
   - Implement gNMI Subscribe RPC (stream, once, poll modes)
   - Collect system metrics at configurable intervals (default: 100ms)
   - Support both Linux and macOS
   - Use YAML configuration file for settings
   - Serve metrics via gNMI path structure

2. **Metrics Collection**:
   - CPU: usage percentage, per-core stats, load averages
   - Memory: total, used, available, swap stats
   - Network: interface stats (rx/tx bytes, packets, errors)
   - OS: uptime, hostname, OS version, kernel version
   - Cross-platform support (Linux and macOS)

3. **gNMI Collector**:
   - Use gnmic library for subscription
   - Connect to gNMI server
   - Subscribe to telemetry paths
   - Output collected metrics (stdout, file, or metrics endpoint)

4. **Configuration**:
   - YAML-based configuration
   - Configurable sampling frequency (default: 100ms)
   - Server address, port, TLS settings
   - Subscription paths and modes

### Technical Stack
- Language: Go 1.21+
- gNMI Protocol: github.com/openconfig/gnmi
- gNMI Client: github.com/openconfig/gnmic
- System metrics: github.com/shirou/gopsutil/v3
- Configuration: gopkg.in/yaml.v3
- gRPC: google.golang.org/grpc

## Implementation Steps

### Phase 1: Project Setup and Dependencies
1. Initialize Go module: `go mod init github.com/yourusername/gnmi-telemetry`
2. Install core dependencies:
   ```bash
   go get github.com/openconfig/gnmi@latest
   go get github.com/openconfig/gnmic@latest
   go get github.com/shirou/gopsutil/v3@latest
   go get gopkg.in/yaml.v3
   go get google.golang.org/grpc@latest
   go get google.golang.org/protobuf@latest
   ```
3. Create directory structure as outlined above
4. Create initial Makefile with build, run, and test targets

### Phase 2: Configuration System
1. Define configuration structures in `pkg/config/`:
   - ServerConfig: port, TLS settings, sampling interval, enabled metrics
   - CollectorConfig: server address, subscription paths, output format
2. Implement YAML loading and validation
3. Create default configuration files in `configs/`:
   - `server.yaml`: default port 50051, sampling 100ms, all metrics enabled
   - `collector.yaml`: target localhost:50051, subscribe to all paths

### Phase 3: Metrics Collection
1. Implement metrics collectors in `pkg/metrics/`:
   - `cpu.go`: CPU metrics using gopsutil
   - `memory.go`: Memory metrics using gopsutil
   - `network.go`: Network interface metrics using gopsutil
   - `os.go`: OS information using gopsutil
   - `collector.go`: Orchestrator that samples all metrics at configured interval
2. Design gNMI path structure:
   ```
   /system/cpu/utilization
   /system/cpu/cores/{id}/utilization
   /system/memory/total
   /system/memory/used
   /system/network/interfaces/{name}/rx-bytes
   /system/os/uptime
   ```
3. Implement timestamp handling (use Unix nanoseconds)
4. Handle cross-platform differences (Linux vs macOS)

### Phase 4: gNMI Server Implementation
1. Implement gNMI server in `pkg/server/`:
   - Set up gRPC server with gNMI service
   - Implement Subscribe RPC handler
   - Support STREAM mode (continuous updates at sampling interval)
   - Support ONCE mode (single snapshot)
   - Support POLL mode (on-demand updates)
2. Integrate metrics collection:
   - Start metric collectors with configured sampling frequency
   - Maintain in-memory cache of latest metrics
   - Stream updates to active subscriptions
3. Implement path filtering (clients can subscribe to specific paths)
4. Add proper error handling and logging
5. Implement graceful shutdown

### Phase 5: gNMI Collector Implementation
1. Implement collector in `pkg/collector/`:
   - Use gnmic library to create gNMI client
   - Connect to gNMI server with retry logic
   - Subscribe to configured paths
   - Handle subscription responses
2. Implement output handlers:
   - Stdout (JSON formatted)
   - File output (JSONL)
   - Optional: Prometheus exporter endpoint
3. Add reconnection logic for resilience
4. Implement signal handling for graceful shutdown

### Phase 6: CLI Applications
1. Create `cmd/server/main.go`:
   - Parse command-line flags (config file path, log level)
   - Load configuration
   - Initialize and start gNMI server
   - Handle OS signals for graceful shutdown
2. Create `cmd/collector/main.go`:
   - Parse command-line flags
   - Load configuration
   - Initialize and start collector
   - Handle OS signals

### Phase 7: Testing and Documentation
1. Write unit tests for:
   - Configuration parsing
   - Metrics collection (mock system calls)
   - Path matching and filtering
   - gNMI message encoding/decoding
2. Write integration tests:
   - Start server and collector in test
   - Verify end-to-end data flow
   - Test different subscription modes
3. Create README.md with:
   - Project overview
   - Installation instructions
   - Usage examples
   - Configuration reference
   - gNMI path documentation
4. Add example configuration files with comments

### Phase 8: Build and Deployment
1. Complete Makefile with targets:
   - `make build`: Build both server and collector
   - `make test`: Run all tests
   - `make run-server`: Run server with default config
   - `make run-collector`: Run collector with default config
   - `make clean`: Clean build artifacts
2. Add Dockerfile for containerized deployment (optional)
3. Test on both Linux and macOS

## Key Design Decisions

### Sampling Frequency
- Default: 100ms (configurable via YAML)
- Separate goroutine for each metric type to avoid blocking
- Use ticker for consistent sampling intervals
- Metrics are cached and served to multiple subscribers without re-collection

### gNMI Path Structure
Follow OpenConfig-style paths:
```
/system/cpu/utilization        # Overall CPU %
/system/cpu/cores/0/utilization # Per-core CPU %
/system/memory/used            # Used memory in bytes
/system/network/interfaces/eth0/rx-bytes
```

### Data Types
- Use gNMI TypedValue with appropriate types (IntVal, UintVal, FloatVal)
- Timestamps in nanoseconds (Unix epoch)
- All metrics as Update messages in SubscribeResponse

### Error Handling
- Log errors but continue operation where possible
- Graceful degradation if certain metrics unavailable
- Proper gRPC status codes for client errors

## Testing Strategy

1. **Unit Tests**: Test individual components (config parsing, metric collection)
2. **Integration Tests**: Test server-collector interaction
3. **Manual Testing**: 
   - Use gnmic CLI to test server: `gnmic -a localhost:50051 subscribe --path /system/cpu/utilization`
   - Verify metrics on both Linux and macOS
   - Test different sampling frequencies
   - Test subscription modes (stream, once, poll)

## Success Criteria

- [ ] gNMI server starts and accepts connections
- [ ] Server collects CPU, memory, network, and OS metrics
- [ ] Sampling frequency configurable via YAML (default 100ms)
- [ ] Server implements gNMI Subscribe RPC (STREAM mode minimum)
- [ ] Collector successfully subscribes and receives metrics
- [ ] Works on both Linux and macOS
- [ ] Clean shutdown on SIGTERM/SIGINT
- [ ] Comprehensive documentation and examples

## Commands for Claude Code

Start Claude Code and use these commands:

```bash
# Initialize the project
claude "Create the gnmi-telemetry project structure following the claude.md specification. Start with project initialization, directory creation, and go.mod setup."

# Phase by phase implementation
claude "Implement Phase 1: Set up the project structure, initialize go.mod, add all dependencies, and create the Makefile."

claude "Implement Phase 2: Create the configuration system in pkg/config/ with YAML support. Create example server.yaml and collector.yaml in configs/ with sensible defaults including 100ms sampling."

claude "Implement Phase 3: Create all metrics collectors in pkg/metrics/. Implement CPU, memory, network, and OS metrics collection using gopsutil with cross-platform support for Linux and macOS."

claude "Implement Phase 4: Create the gNMI server in pkg/server/. Implement the Subscribe RPC handler with STREAM mode support, integrate metrics collection with configurable sampling frequency."

claude "Implement Phase 5: Create the gNMI collector in pkg/collector/ using gnmic. Implement subscription logic and output handlers (stdout JSON)."

claude "Implement Phase 6: Create cmd/server/main.go and cmd/collector/main.go with proper CLI argument parsing and graceful shutdown."

claude "Implement Phase 7: Add unit tests for configuration and metrics. Add a basic integration test. Create comprehensive README.md."

claude "Implement Phase 8: Complete the Makefile with all build targets. Test the full system on the current platform."
```

## Tips for Working with Claude Code

1. **Incremental Development**: Follow the phases sequentially. Don't try to build everything at once.

2. **Verification**: After each phase, ask Claude to verify the implementation:
   ```bash
   claude "Review the current implementation and verify it matches the requirements in claude.md. Run any tests and check for errors."
   ```

3. **Testing**: Test each component as you build:
   ```bash
   claude "Run the server and verify it starts correctly. Show me the logs."
   claude "Run the collector and verify it connects to the server and receives metrics."
   ```

4. **Debugging**: If something doesn't work:
   ```bash
   claude "Debug the gNMI server startup error. Check the configuration loading and gRPC server initialization."
   ```

5. **Platform-Specific Issues**: Test on your target platform:
   ```bash
   claude "Verify the metrics collection works correctly on macOS. Check the CPU and memory metrics specifically."
   ```

## Additional Features (Optional Enhancements)

After core implementation, consider:
- TLS/mTLS support for secure connections
- Prometheus exporter in collector
- Health check endpoint
- Metrics aggregation (min/max/avg over time windows)
- Support for POLL and ONCE subscription modes
- Rate limiting for subscriptions
- Persistent storage of historical metrics

## Common Issues and Solutions

1. **gopsutil platform differences**: Use build tags or runtime checks for OS-specific code
2. **gRPC connection issues**: Ensure server is listening before starting collector
3. **High CPU from 100ms sampling**: Use efficient collection methods, consider pooling
4. **Path matching**: Implement proper prefix matching for gNMI paths
5. **Memory leaks in long-running subscriptions**: Use context cancellation properly

## Example Usage

After implementation:

```bash
# Terminal 1: Start server
make run-server
# or
./bin/server -config configs/server.yaml

# Terminal 2: Start collector
make run-collector
# or
./bin/collector -config configs/collector.yaml

# Terminal 3: Test with gnmic CLI
gnmic -a localhost:50051 subscribe --path /system/cpu/utilization --stream-mode stream
```

---

**Note**: This specification is designed for Claude Code. Paste sections of this file into Claude Code prompts, or reference it when asking Claude to implement specific features. The phased approach ensures steady progress with verifiable milestones.
