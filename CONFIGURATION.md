# DNSTurbo Network Configuration Profiles

This guide provides tested configuration profiles for different network scenarios. Choose the profile that best matches your use case, then adjust individual settings as needed.

---

## Table of Contents

1. [Local Network (LAN)](#local-network-lan)
2. [Standard Internet](#standard-internet)
3. [High-Latency Networks](#high-latency-networks)
4. [Unreliable/Mobile Networks](#unreliablemobile-networks)
5. [High-Throughput Servers](#high-throughput-servers)
6. [Stealth/Anti-Detection](#stealthanti-detection)
7. [Resource-Constrained Devices](#resource-constrained-devices)
8. [Long-Distance International](#long-distance-international)
9. [Congested/Monitored Networks](#congestedmonitored-networks)

---

## Local Network (LAN)

**Use this for:** Testing, internal networks, same office/building, high-speed connections (< 1ms latency)

### Server Configuration

```bash
#!/bin/bash
# local-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="LocalTestKey123"

# Aggressive timeouts (LAN is fast and reliable)
export DNSTURBO_RTO_INITIAL_MS=50
export DNSTURBO_RTO_MAX_MS=500
export DNSTURBO_KEEPALIVE_MS=5000

# Small packets (LAN bandwidth is plentiful)
export DNSTURBO_DNS_MIN_LEN=512
export DNSTURBO_MAX_PLAINTEXT=400
export DNSTURBO_MAX_CHUNK=2048

# Moderate buffering
export DNSTURBO_MAX_STREAMS=500
export DNSTURBO_UDP_QUEUE_PACKETS=16384
export DNSTURBO_UDP_QUEUE_MB=32
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=8000

# Metrics
export DNSTURBO_METRICS_MS=5000

./dnsturbo server
```

### Client Configuration

```bash
#!/bin/bash
# local-client.sh

export DNSTURBO_SERVER=192.168.1.100:8555  # Replace with actual server IP
export DNSTURBO_SOCKS=127.0.0.1:1080
export DNSTURBO_PSK="LocalTestKey123"

# Match server settings
export DNSTURBO_RTO_INITIAL_MS=50
export DNSTURBO_RTO_MAX_MS=500
export DNSTURBO_KEEPALIVE_MS=5000
export DNSTURBO_DNS_MIN_LEN=512
export DNSTURBO_MAX_PLAINTEXT=400

./dnsturbo client
```

### Key Characteristics

- Very low latency (< 10 ms)
- High reliability (packet loss < 0.1%)
- Fast retransmission (50 ms initial)
- Small packets to reduce overhead

### Expected Performance

- Throughput: 10-50 Mbps
- Latency: 1-5 ms
- Connections: Stable, no reconnects

---

## Standard Internet

**Use this for:** Typical WAN, home internet, office to cloud, most production setups

### Server Configuration

```bash
#!/bin/bash
# internet-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="$(openssl rand -base64 32)"  # Generate strong PSK

# Standard timeouts for typical internet conditions
export DNSTURBO_RTO_INITIAL_MS=250
export DNSTURBO_RTO_MAX_MS=2500
export DNSTURBO_KEEPALIVE_MS=10000
export DNSTURBO_CONNECT_TIMEOUT_MS=8000

# Realistic DNS packet sizes
export DNSTURBO_DNS_MIN_LEN=1500
export DNSTURBO_MAX_PLAINTEXT=1200
export DNSTURBO_MAX_CHUNK=1024
export DNSTURBO_DNS_PAD_VARIANCE=32

# Good balance for multi-user
export DNSTURBO_MAX_STREAMS=2000
export DNSTURBO_MAX_CONNECTS=64
export DNSTURBO_UDP_QUEUE_PACKETS=32768
export DNSTURBO_UDP_QUEUE_MB=64
export DNSTURBO_CONTROL_QUEUE_PACKETS=8192

# Flow control
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=16000
export DNSTURBO_GLOBAL_INFLIGHT_MB=96
export DNSTURBO_PER_STREAM_INFLIGHT=32

# Monitoring
export DNSTURBO_METRICS_MS=10000
export DNSTURBO_METRICS_ADDR=127.0.0.1:9090

./dnsturbo server
```

### Client Configuration

```bash
#!/bin/bash
# internet-client.sh

export DNSTURBO_SERVER=example.com:8555  # Your server address
export DNSTURBO_SOCKS=127.0.0.1:1080
export DNSTURBO_PSK="$(cat /path/to/psk.txt)"  # Store PSK securely

# Match server timeouts
export DNSTURBO_RTO_INITIAL_MS=250
export DNSTURBO_RTO_MAX_MS=2500
export DNSTURBO_KEEPALIVE_MS=10000
export DNSTURBO_CONNECT_TIMEOUT_MS=8000

# DNS settings
export DNSTURBO_DNS_MIN_LEN=1500
export DNSTURBO_MAX_PLAINTEXT=1200
export DNSTURBO_DNS_PAD_VARIANCE=32

./dnsturbo client
```

### Key Characteristics

- Typical latency: 20-100 ms
- Typical packet loss: 0.1-1%
- Variable throughput
- Occasional congestion

### Expected Performance

- Throughput: 5-20 Mbps
- Latency: 30-150 ms
- Stable connections

### Monitoring

Check metrics endpoint:
```bash
watch -n 5 'curl -s http://127.0.0.1:9090/metrics | grep dnsturbo'
```

---

## High-Latency Networks

**Use this for:** Satellite, intercontinental links, geosynchronous connections, latency > 200 ms

### Server Configuration

```bash
#!/bin/bash
# high-latency-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="$(openssl rand -base64 32)"

# Aggressive retransmission for high latency
export DNSTURBO_RTO_INITIAL_MS=2000
export DNSTURBO_RTO_MAX_MS=15000
export DNSTURBO_KEEPALIVE_MS=30000
export DNSTURBO_CONNECT_TIMEOUT_MS=30000

# Allow more inflight packets (latency x bandwidth product)
export DNSTURBO_PER_STREAM_INFLIGHT=128
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=50000
export DNSTURBO_GLOBAL_INFLIGHT_MB=256

# Larger packets to reduce DNS query overhead
export DNSTURBO_DNS_MIN_LEN=3000
export DNSTURBO_MAX_PLAINTEXT=2400
export DNSTURBO_MAX_CHUNK=2048

# Tolerant session management
export DNSTURBO_SESSION_SUSPECT_AFTER_MS=60000
export DNSTURBO_SESSION_EXPIRE_AFTER_MS=600000
export DNSTURBO_STREAM_IDLE_TIMEOUT_MS=600000

# Recovery settings
export DNSTURBO_RECONNECT_MAX_BACKOFF_MS=300000
export DNSTURBO_UDP_RECOVER_ATTEMPTS=15

# Moderate scale
export DNSTURBO_MAX_STREAMS=1000
export DNSTURBO_UDP_QUEUE_PACKETS=65536
export DNSTURBO_UDP_QUEUE_MB=128

./dnsturbo server
```

### Client Configuration

```bash
#!/bin/bash
# high-latency-client.sh

export DNSTURBO_SERVER=satellite.example.com:8555
export DNSTURBO_SOCKS=127.0.0.1:1080
export DNSTURBO_PSK="$(cat /path/to/psk.txt)"

# Match server settings
export DNSTURBO_RTO_INITIAL_MS=2000
export DNSTURBO_RTO_MAX_MS=15000
export DNSTURBO_KEEPALIVE_MS=30000
export DNSTURBO_CONNECT_TIMEOUT_MS=30000
export DNSTURBO_PER_STREAM_INFLIGHT=128

export DNSTURBO_DNS_MIN_LEN=3000
export DNSTURBO_MAX_PLAINTEXT=2400

./dnsturbo client
```

### Key Characteristics

- High latency: 200-600 ms (satellite), 50-200 ms (intercontinental)
- Packet loss: 1-5%
- Limited bandwidth x latency product
- Long round-trip times

### Tuning Tips

- Increase inflight packets to utilize link capacity
- Use larger DNS packets to reduce query frequency
- Accept longer timeouts (200-600 ms normal)
- Monitor with: `watch -n 5 'curl -s http://server:9090/metrics | grep -E "(Retx|StreamsOpen)"'`

### Expected Performance

- Throughput: 1-10 Mbps
- Latency: 200-800 ms (normal)
- Stable if configured correctly

---

## Unreliable/Mobile Networks

**Use this for:** 4G/5G mobile, WiFi hotspots, airport WiFi, networks with frequent disconnects

### Server Configuration

```bash
#!/bin/bash
# mobile-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="$(openssl rand -base64 32)"

# Conservative timeouts (networks are flaky)
export DNSTURBO_RTO_INITIAL_MS=500
export DNSTURBO_RTO_MAX_MS=5000
export DNSTURBO_KEEPALIVE_MS=15000
export DNSTURBO_CONNECT_TIMEOUT_MS=15000

# Fast detection of dead connections
export DNSTURBO_SESSION_SUSPECT_AFTER_MS=10000
export DNSTURBO_STREAM_IDLE_TIMEOUT_MS=120000

# Aggressive recovery
export DNSTURBO_FAST_RETX_DUP_ACK=2
export DNSTURBO_UDP_RECOVER_ATTEMPTS=20
export DNSTURBO_RECONNECT_MAX_BACKOFF_MS=180000

# Small to medium packets (cellular bandwidth constraints)
export DNSTURBO_DNS_MIN_LEN=1200
export DNSTURBO_MAX_PLAINTEXT=900
export DNSTURBO_MAX_CHUNK=768
export DNSTURBO_DNS_PAD_VARIANCE=16

# Conservative buffering (mobile devices have limited RAM)
export DNSTURBO_MAX_STREAMS=500
export DNSTURBO_UDP_QUEUE_PACKETS=8192
export DNSTURBO_UDP_QUEUE_MB=32
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=4000
export DNSTURBO_GLOBAL_INFLIGHT_MB=48

# Per-stream limits to handle individual bad connections
export DNSTURBO_PER_STREAM_INFLIGHT=16

./dnsturbo server
```

### Client Configuration

```bash
#!/bin/bash
# mobile-client.sh

export DNSTURBO_SERVER=server.example.com:8555
export DNSTURBO_SOCKS=127.0.0.1:1080
export DNSTURBO_PSK="$(cat /path/to/psk.txt)"

# Match server settings
export DNSTURBO_RTO_INITIAL_MS=500
export DNSTURBO_RTO_MAX_MS=5000
export DNSTURBO_KEEPALIVE_MS=15000
export DNSTURBO_CONNECT_TIMEOUT_MS=15000

export DNSTURBO_FAST_RETX_DUP_ACK=2
export DNSTURBO_DNS_MIN_LEN=1200
export DNSTURBO_MAX_PLAINTEXT=900
export DNSTURBO_PER_STREAM_INFLIGHT=16

./dnsturbo client
```

### Key Characteristics

- Variable latency: 20-200 ms
- Packet loss: 2-10%
- Frequent network switches (WiFi ↔ cellular)
- Intermittent connectivity

### Optimization Tips

- Use small packets (reduce retransmit cost on loss)
- Fast retransmit detection (2 dup ACKs instead of 3)
- Aggressive keepalive (catch dead connections early)
- Limited buffering (save battery/memory)

### Expected Performance

- Throughput: 1-10 Mbps (variable)
- Frequent reconnects (normal)
- Some sessions may fail (acceptable)

---

## High-Throughput Servers

**Use this for:** Data centers, high-capacity servers, supporting 100+ concurrent users

### Server Configuration

```bash
#!/bin/bash
# high-throughput-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="$(openssl rand -base64 32)"

# Standard internet timeouts
export DNSTURBO_RTO_INITIAL_MS=250
export DNSTURBO_RTO_MAX_MS=2500
export DNSTURBO_KEEPALIVE_MS=10000

# Support many concurrent connections
export DNSTURBO_MAX_STREAMS=10000
export DNSTURBO_MAX_CONNECTS=256
export DNSTURBO_CONNECT_QUEUE=2048

# Aggressive buffering (server has plenty of RAM)
export DNSTURBO_UDP_QUEUE_PACKETS=131072
export DNSTURBO_UDP_QUEUE_MB=512
export DNSTURBO_CONTROL_QUEUE_PACKETS=32768

# Global flow control for sustained throughput
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=100000
export DNSTURBO_GLOBAL_INFLIGHT_MB=512
export DNSTURBO_PER_STREAM_INFLIGHT=64

# Larger DNS packets for efficiency
export DNSTURBO_DNS_MIN_LEN=2000
export DNSTURBO_MAX_PLAINTEXT=1600
export DNSTURBO_MAX_CHUNK=2048

# Multiple UDP workers to utilize CPU cores
export DNSTURBO_UDP_WORKERS=4

# Extended session/stream lifetimes
export DNSTURBO_STREAM_IDLE_TIMEOUT_MS=300000
export DNSTURBO_SESSION_EXPIRE_AFTER_MS=600000

# Metrics for monitoring
export DNSTURBO_METRICS_MS=5000
export DNSTURBO_METRICS_ADDR=0.0.0.0:9090

./dnsturbo server
```

### Systemd Service File

```ini
[Unit]
Description=DNSTurbo High-Throughput Server
After=network.target

[Service]
Type=simple
User=dnsturbo
WorkingDirectory=/opt/dnsturbo
EnvironmentFile=/etc/dnsturbo/server.env
ExecStart=/opt/dnsturbo/dnsturbo server
Restart=on-failure
RestartSec=10s
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

### Monitoring Script

```bash
#!/bin/bash
# monitor-server.sh

METRICS_URL="http://localhost:9090/metrics"

while true; do
  echo "=== $(date) ==="
  curl -s "$METRICS_URL" | grep -E "TxBytes|RxBytes|Retx|StreamsOpen|OpenFail"
  sleep 5
done
```

### Expected Performance

- Throughput: 100+ Mbps sustained
- Latency: 30-100 ms
- Supports 1000+ concurrent connections
- CPU bound, not memory bound

### Scaling Tips

- Increase `UDP_WORKERS` to match CPU cores
- Monitor connection rate: `grep OpenOK /metrics`
- Watch queue utilization: `grep QueueDrop /metrics`
- Adjust `MAX_STREAMS` based on memory available

---

## Stealth/Anti-Detection

**Use this for:** Restricted networks, monitored networks, networks with DNS filtering, censorship circumvention

### Server Configuration

```bash
#!/bin/bash
# stealth-server.sh

export DNSTURBO_LISTEN=0.0.0.0:53  # Masquerade as DNS server (requires root)
export DNSTURBO_PSK="$(openssl rand -base64 32)"

# Make packets indistinguishable from real DNS
export DNSTURBO_DNS_MIN_LEN=1500
export DNSTURBO_MAX_PLAINTEXT=1200
export DNSTURBO_MAX_CHUNK=1024
export DNSTURBO_DNS_PAD_VARIANCE=128  # High variance

# Use well-known domains (hard to block without breaking internet)
export DNSTURBO_CDN_DOMAINS="google.com,cloudflare.com,quad9.net,opendns.com"

# Standard timeouts (don't appear "weird")
export DNSTURBO_RTO_INITIAL_MS=250
export DNSTURBO_RTO_MAX_MS=2500
export DNSTURBO_KEEPALIVE_MS=15000  # Slightly longer

# Conservative scale (avoid excessive traffic patterns)
export DNSTURBO_MAX_STREAMS=500
export DNSTURBO_UDP_QUEUE_PACKETS=16384
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=8000

# Disable metrics (avoid telemetry leakage)
# Do NOT set DNSTURBO_METRICS_ADDR

./dnsturbo server
```

### Client Configuration

```bash
#!/bin/bash
# stealth-client.sh

export DNSTURBO_SERVER=legitimate-domain.com:53
export DNSTURBO_SOCKS=127.0.0.1:1080
export DNSTURBO_PSK="$(cat /path/to/psk.txt)"

# Match server
export DNSTURBO_DNS_MIN_LEN=1500
export DNSTURBO_MAX_PLAINTEXT=1200
export DNSTURBO_DNS_PAD_VARIANCE=128
export DNSTURBO_RTO_INITIAL_MS=250
export DNSTURBO_RTO_MAX_MS=2500

./dnsturbo client
```

### Key Characteristics

- Packets look like legitimate DNS (hard to fingerprint)
- Domains are major CDNs/public services
- Packet size variance prevents pattern matching
- No telemetry/metrics exposed

### Anti-Detection Tips

1. **Use port 53** (DNS port), requires root
2. **Vary packet sizes** with `DNS_PAD_VARIANCE=128-256`
3. **Use popular domains** (google.com, cloudflare.com)
4. **Disable metrics** to avoid local telemetry
5. **Keep moderate throughput** (avoid suspicious traffic peaks)
6. **Randomize timing** with delayed ACKs
7. **Test with:** DNS filtering tools to verify legitimacy

### Expected Performance

- Throughput: 2-10 Mbps (depends on inspection)
- Higher packet overhead (padding)
- May be rate-limited by network

---

## Resource-Constrained Devices

**Use this for:** Raspberry Pi, embedded systems, low-memory devices, IoT, older hardware

### Server Configuration (Minimal)

```bash
#!/bin/bash
# embedded-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="EmbeddedKey123"

# Minimal resource usage
export DNSTURBO_MAX_STREAMS=100  # Very limited
export DNSTURBO_UDP_QUEUE_PACKETS=4096
export DNSTURBO_UDP_QUEUE_MB=8
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=2000
export DNSTURBO_GLOBAL_INFLIGHT_MB=16
export DNSTURBO_PER_STREAM_INFLIGHT=8

# Small packets
export DNSTURBO_DNS_MIN_LEN=512
export DNSTURBO_MAX_PLAINTEXT=400
export DNSTURBO_MAX_CHUNK=512

# Conservative timeouts
export DNSTURBO_RTO_INITIAL_MS=500
export DNSTURBO_RTO_MAX_MS=5000
export DNSTURBO_KEEPALIVE_MS=20000

# Disable expensive features
# (Don't set DNSTURBO_METRICS_ADDR)

./dnsturbo server
```

### Client Configuration (Minimal)

```bash
#!/bin/bash
# embedded-client.sh

export DNSTURBO_SERVER=192.168.1.1:8555
export DNSTURBO_SOCKS=127.0.0.1:1080
export DNSTURBO_PSK="EmbeddedKey123"

export DNSTURBO_MAX_STREAMS=50
export DNSTURBO_DNS_MIN_LEN=512
export DNSTURBO_MAX_PLAINTEXT=400

./dnsturbo client
```

### Expected Performance

- Throughput: 1-5 Mbps
- CPU: Low usage
- RAM: 50-200 MB
- Suitable for light use only

### Optimization Tips

- Run in background: `nohup ./dnsturbo server &`
- Monitor memory: `watch free -h`
- Limit CPU: `cpulimit -l 50 ./dnsturbo server` (50% max)

---

## Long-Distance International

**Use this for:** Transpacific, transatlantic, intercontinental, latency > 150 ms, high jitter

### Server Configuration

```bash
#!/bin/bash
# intercontinental-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="$(openssl rand -base64 32)"

# High jitter tolerance
export DNSTURBO_RTO_INITIAL_MS=1000
export DNSTURBO_RTO_MAX_MS=10000
export DNSTURBO_KEEPALIVE_MS=20000
export DNSTURBO_CONNECT_TIMEOUT_MS=20000

# High latency x bandwidth: keep many packets in flight
export DNSTURBO_PER_STREAM_INFLIGHT=256
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=100000
export DNSTURBO_GLOBAL_INFLIGHT_MB=512

# Handle jitter with delayed ACKs
export DNSTURBO_DELAYED_ACK_MS=100

# Longer idle timeouts (links take time to establish)
export DNSTURBO_STREAM_IDLE_TIMEOUT_MS=600000
export DNSTURBO_SESSION_EXPIRE_AFTER_MS=900000

# Larger packets (reduce DNS query frequency)
export DNSTURBO_DNS_MIN_LEN=3000
export DNSTURBO_MAX_PLAINTEXT=2400
export DNSTURBO_MAX_CHUNK=2048

# Moderate scale
export DNSTURBO_MAX_STREAMS=1000
export DNSTURBO_UDP_QUEUE_PACKETS=65536
export DNSTURBO_UDP_QUEUE_MB=256

./dnsturbo server
```

### Key Characteristics

- Latency: 150-400 ms
- Jitter: 50-200 ms
- Packet loss: 0.5-2%
- High latency x bandwidth product

### Tuning Strategy

1. Calculate BDP (Bandwidth-Delay Product): `Bandwidth × RTT`
   - Example: 10 Mbps × 200 ms = 2.5 Mbps·ms = ~312 KB
   - Set `GLOBAL_INFLIGHT_MB` to 2-5× this value

2. Use formula: `PER_STREAM_INFLIGHT = (BDP / MAX_STREAMS) × 1.5`

3. Increase `RTO_MAX_MS` to handle jitter spikes

### Expected Performance

- Throughput: 5-20 Mbps (depends on path)
- Setup time: 30-60 seconds
- Stable once established

---

## Congested/Monitored Networks

**Use this for:** Corporate networks with inspection, QoS limitations, rate-limited networks, firewalls with DPI

### Server Configuration

```bash
#!/bin/bash
# congested-server.sh

export DNSTURBO_LISTEN=0.0.0.0:8555
export DNSTURBO_PSK="$(openssl rand -base64 32)"

# Be conservative with packet sizes (avoid inspection triggers)
export DNSTURBO_DNS_MIN_LEN=800
export DNSTURBO_MAX_PLAINTEXT=600
export DNSTURBO_MAX_CHUNK=512
export DNSTURBO_DNS_PAD_VARIANCE=64

# Slow down to avoid rate limits
export DNSTURBO_RTO_INITIAL_MS=1000
export DNSTURBO_RTO_MAX_MS=8000
export DNSTURBO_KEEPALIVE_MS=20000

# Respect QoS by limiting concurrent transfers
export DNSTURBO_MAX_STREAMS=200
export DNSTURBO_MAX_CONNECTS=16
export DNSTURBO_GLOBAL_INFLIGHT_PACKETS=2000
export DNSTURBO_GLOBAL_INFLIGHT_MB=32

# Spread traffic to avoid burst detection
export DNSTURBO_UDP_QUEUE_PACKETS=4096
export DNSTURBO_DELAYED_ACK_MS=50

# Use real-looking domains
export DNSTURBO_CDN_DOMAINS="google.com,cloudflare.com,microsoft.com,apple.com"

./dnsturbo server
```

### Key Characteristics

- Rate limiting: 1-10 Mbps
- DPI inspection: Possible
- Flow tracking: Active
- Connection monitoring: Heavy

### Anti-Inspection Tips

1. Use small, irregular packets
2. Avoid bursty patterns
3. Spread connections over time
4. Use common domains
5. Implement traffic shaping (smooth, not bursty)
6. Disable metrics endpoint

### Traffic Shaping Script

```bash
#!/bin/bash
# Shape traffic to 5 Mbps limit
tc qdisc add dev eth0 root tbf rate 5mbit burst 32kbit latency 400ms
```

### Expected Performance

- Throughput: 1-5 Mbps (limited by policy)
- Latency: 100-500 ms (inspection delay)
- Stability: Depends on inspection tolerance

---

## Configuration Comparison Table

| Scenario | RTO_INIT | MAX_STREAMS | DNS_MIN | GLOBAL_INFLIGHT_MB | KEEPALIVE |
|----------|----------|-------------|---------|-------------------|-----------|
| LAN | 50 ms | 500 | 512 B | 32 | 5 s |
| Internet | 250 ms | 2000 | 1500 B | 96 | 10 s |
| High-Latency | 2000 ms | 1000 | 3000 B | 256 | 30 s |
| Mobile | 500 ms | 500 | 1200 B | 48 | 15 s |
| High-Throughput | 250 ms | 10000 | 2000 B | 512 | 10 s |
| Stealth | 250 ms | 500 | 1500 B | 64 | 15 s |
| Embedded | 500 ms | 100 | 512 B | 16 | 20 s |
| Intercontinental | 1000 ms | 1000 | 3000 B | 512 | 20 s |
| Congested | 1000 ms | 200 | 800 B | 32 | 20 s |

---

## Quick Start: Choose Your Profile

1. **Run locally (testing):** Copy `local-server.sh`
2. **Home/office to cloud:** Copy `internet-server.sh`
3. **Mobile client:** Copy `mobile-client.sh`
4. **Data center:** Copy `high-throughput-server.sh`
5. **Restricted network:** Copy `stealth-server.sh`
6. **Slow/distant server:** Copy `intercontinental-server.sh`
7. **Limited device:** Copy `embedded-server.sh`
8. **Corporate network:** Copy `congested-server.sh`

## Customization

After choosing a profile:

1. Set `DNSTURBO_PSK` to a strong random value
2. Update `DNSTURBO_LISTEN` or `DNSTURBO_SERVER` with actual addresses
3. Run the script: `bash profile.sh`
4. Monitor: `curl http://localhost:9090/metrics | grep -E "Tx|Rx|Retx"`
5. Adjust settings based on observed metrics

## Performance Tuning Workflow

1. **Establish baseline:** Run with defaults for your scenario
2. **Check metrics:** Look for `QueueDrop`, `RetxDue`, `OpenFail`
3. **Identify bottleneck:**
   - High `QueueDrop` → Increase `UDP_QUEUE_*` or `GLOBAL_INFLIGHT_*`
   - High `RetxDue` → Increase `RTO_INITIAL_MS` and `RTO_MAX_MS`
   - High `OpenFail` → Increase `MAX_STREAMS` or `MAX_CONNECTS`
4. **Adjust one setting** at a time
5. **Re-test** for 5 minutes
6. **Repeat** until metrics are healthy

## Debugging Commands

```bash
# Watch metrics in real-time
watch -n 2 'curl -s http://localhost:9090/metrics | grep -v "^#"'

# Count retransmissions
curl -s http://localhost:9090/metrics | grep "Retx"

# Check queue health
curl -s http://localhost:9090/metrics | grep "Drop"

# Monitor connection lifecycle
curl -s http://localhost:9090/metrics | grep "Open"

# Full metrics export
curl -s http://localhost:9090/metrics > /tmp/metrics.txt && cat /tmp/metrics.txt
```
