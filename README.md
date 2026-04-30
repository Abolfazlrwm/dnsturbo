# DNSTurbo v6

A high-performance DNS-based tunnel that encodes data within DNS queries and responses. DNSTurbo enables secure, covert communication by leveraging DNS as a transport layer, making it useful for scenarios where conventional tunnels are restricted.

## Features

- **DNS-based tunneling**: Encodes data as DNS queries/responses using realistic CDN domains
- **Encrypted communication**: AES-GCM encryption with pre-shared key authentication
- **SOCKS5 proxy support**: Client mode includes a SOCKS proxy for transparent application tunneling
- **High performance**: Optimized for throughput with configurable queuing, retransmission, and flow control
- **Production-ready**: Includes session management, error recovery, and extensive metrics
- **Flexible configuration**: 30+ environment variables for tuning protocol behavior

## Building

### Prerequisites

- Go 1.22 or later
- golang.org/x/crypto (auto-fetched by go build)

### Compile

```bash
cd v6
go build -o dnsturbo
```

Or install globally:

```bash
go install
```

## Usage

### Server Mode

Start the tunnel server:

```bash
./dnsturbo server --listen 0.0.0.0:8555 --psk "your-secret-key"
```

**Flags:**
- `--listen`: Bind address for incoming DNS tunnels (default: 0.0.0.0:8555)
- `--psk`: Pre-shared key for encryption (default: loaded from env or config)

### Client Mode

Start the tunnel client with SOCKS proxy:

```bash
./dnsturbo client --server 1.2.3.4:8555 --socks 127.0.0.1:1080 --psk "your-secret-key"
```

**Flags:**
- `--server`: Server address to tunnel through (default: 127.0.0.1:8555)
- `--socks`: Local SOCKS proxy bind address (default: 127.0.0.1:1133)
- `--psk`: Pre-shared key (must match server)

Once running, configure applications to use `127.0.0.1:1080` (or your specified SOCKS address) as their SOCKS5 proxy.

## Configuration

All configuration can be set via environment variables. Key variables:

### Network
- `DNSTURBO_LISTEN`: Server listen address (default: 0.0.0.0:8555)
- `DNSTURBO_SERVER`: Client target server (default: 127.0.0.1:8555)
- `DNSTURBO_SOCKS`: Client SOCKS bind address (default: 127.0.0.1:1133)
- `DNSTURBO_MASTER_PSK`: Pre-shared encryption key (default: my_very_secret_key_change_it)

### Protocol Tuning
- `DNSTURBO_DNS_MIN_LEN`: Minimum DNS packet size (default: 1500)
- `DNSTURBO_MAX_PLAINTEXT`: Max plaintext per message (default: 1200)
- `DNSTURBO_MAX_CHUNK`: Max chunk size (default: 1024)
- `DNSTURBO_DNS_PAD_VARIANCE`: Padding variance in bytes (default: 32)

### Queue and Buffer Management
- `DNSTURBO_UDP_QUEUE_PACKETS`: UDP queue depth (default: 32768)
- `DNSTURBO_UDP_QUEUE_MB`: UDP queue memory limit in MB (default: 64)
- `DNSTURBO_CONTROL_QUEUE_PACKETS`: Control message queue (default: 8192)
- `DNSTURBO_STREAM_IN_QUEUE`: Stream input queue size (default: 128)
- `DNSTURBO_STREAM_IN_MB`: Stream input buffer in MB (default: 2)

### Connection Management
- `DNSTURBO_MAX_STREAMS`: Max concurrent streams (default: 2000)
- `DNSTURBO_MAX_CONNECTS`: Max concurrent connection attempts (default: 64)
- `DNSTURBO_CONNECT_TIMEOUT_MS`: Timeout for TCP connects (default: 8000)
- `DNSTURBO_STREAM_IDLE_TIMEOUT_MS`: Close idle streams after (default: 180000)
- `DNSTURBO_SESSION_EXPIRE_AFTER_MS`: Expire sessions after (default: 180000)

### Reliability
- `DNSTURBO_RTO_INITIAL_MS`: Initial retransmission timeout (default: 250)
- `DNSTURBO_RTO_MAX_MS`: Max retransmission timeout (default: 2500)
- `DNSTURBO_KEEPALIVE_MS`: Keepalive interval (default: 10000)
- `DNSTURBO_RECONNECT_MAX_BACKOFF_MS`: Max reconnect backoff (default: 60000)
- `DNSTURBO_UDP_RECOVER_ATTEMPTS`: Recovery attempts (default: 5)
- `DNSTURBO_FAST_RETX_DUP_ACK`: Fast retx on N duplicate ACKs (default: 3)

### Monitoring
- `DNSTURBO_METRICS_MS`: Metrics reporting interval (default: 10000)
- `DNSTURBO_METRICS_ADDR`: Prometheus metrics address (optional, empty disables)

### Advanced
- `DNSTURBO_CDN_DOMAINS`: Comma-separated list of domains to use in DNS queries
- `DNSTURBO_UDP_WORKERS`: UDP handler worker threads (default: 1)
- `DNSTURBO_GLOBAL_INFLIGHT_PACKETS`: Global packet inflight limit (default: 16000)
- `DNSTURBO_GLOBAL_INFLIGHT_MB`: Global inflight memory in MB (default: 96)
- `DNSTURBO_TCP_READ_SIZE`: TCP read buffer size (default: 32768)

Example with custom config:

```bash
DNSTURBO_RTO_INITIAL_MS=500 \
DNSTURBO_MAX_STREAMS=5000 \
DNSTURBO_METRICS_ADDR=127.0.0.1:9090 \
./dnsturbo server --listen 0.0.0.0:8555
```

## Architecture

### Core Components

- **main.go**: Entry point and configuration loading
- **session.go**: Session state management
- **handlers.go**: Protocol message handling and state machines
- **loops.go**: Main event loops for UDP and connection management
- **crypto.go**: Encryption/decryption (AES-GCM)
- **dns.go**: DNS packet construction and parsing
- **retx.go**: Retransmission and timeout management
- **socks.go**: SOCKS5 proxy server (client mode)
- **frame.go**: Protocol frame encoding/decoding

### Protocol Phases

The implementation progresses through several phases:

1. **Phase 1**: Handshake with nonce-based authentication
2. **Phase 2**: Session management and recovery
3. **Phase 3**: Fast retransmission and delayed ACKs
4. **Phase 5**: DNS obfuscation with CDN domains and padding
6. **Phase 6**: Metrics collection

## Testing

Run the test suite:

```bash
go test -v ./...
```

Run only stress tests (useful for performance validation):

```bash
go test -v -run Stress ./...
```

Test files:
- `*_test.go`: Unit and integration tests
- `*_stress_test.go`: High-load stress tests

## Metrics

When `DNSTURBO_METRICS_ADDR` is configured, metrics are published in Prometheus format. Key metrics include:

- Packet and byte counts (TX/RX)
- Retransmission statistics
- Stream and session lifecycle events
- Connection failures and timeouts
- Queue and buffer utilization

## License

[Add license information]

## Contributing

[Add contribution guidelines]
