# FAKE-IP Probe Mode Guide

Hides EDGE real IPs during the probing phase to mitigate large-scale attacks as much as possible.
Core idea: in fakeip mode, clients only see FAKE-IP probe items during probing and cannot obtain real node addresses; direct/mixed modes include real items as configured.
At the end of bootstrap, the client receives the selected node's real IP and establishes the business connection.

## Design Motivation

- **Hide real nodes** — in fakeip mode, no real IPs appear in probe or bootstrap traffic; attackers cannot pinpoint nodes by capturing traffic or reading logs.
- **Mixed confusion** — real IPs and FAKE-IPs are mixed in the list with no type markers; even compromising one machine reveals nothing.
- **Mitigate attacks** — large-scale attacks need a target IP first; the IP fog during probing leaves mass attacks with nothing to aim at.

## Workflow

```
            Client
             │
             │ Magic first-packet
             │
             ▼
        Bootstrap Node (Edge)
             │
             │ 1. Collect all probe items from local topology
             │ 2. Generate a one-time random ID per item
             │ 3. Shuffle and deliver (ID/IP/protocol/port)
             │
             ▼
  Client concurrently probes probe-item addresses
             │
             │ report back (ID + latency); failed items omitted
             │
             ▼
         Bootstrap Node
             │
             │ 4. Decode IDs to recover nodes
             │ 5. Compute total latency × weight by type, pick minimum
             │ 6. Issue token, deliver real IP + business port
             │
             ▼
            Client
             │
             │ Token first-packet
             │
             ▼
   Target Edge business port (verify)
             │
             │
             ▼
            Origin
```

## Probe Modes (`probe_mode`)

| Mode | Description |
|------|-------------|
| `direct` | Real IP direct probing (default); the node's real address is reported to clients for latency testing |
| `fakeip` | FAKE-IP probing; the node's real address stays hidden; clients test manually configured addresses for latency estimation |
| `mixed` | Both real items and valid FAKE items are delivered; routing selects the lowest full-path RTT |

## Code Mechanism

- The bootstrap node generates a **one-time random ID** per probe item per bootstrap session to identify probe item origins.
- Codes are combined with IPs and delivered to the client; after probing, the client reports the addresses back along with their **IDs**.
- The bootstrap node decodes each ID to recover the corresponding node, then proceeds with normal routing and token issuance.
- The code mapping lives in the bootstrap session's local scope and is released when the connection ends; codes are regenerated per session with no cross-session reuse.

## FAKE-IP Configuration

```json
"fake_ips": [
  { "ip": "203.0.113.20", "proto": "icmp", "weight": 1.1, "rtt_fallback_ms": 20 },
  { "ip": "203.0.113.21", "proto": "udp", "port": 20002, "weight": 1.0, "rtt_fallback_ms": 5 }
]
```

| Field | Description |
|-------|-------------|
| `ip` | FAKE-IP address (IPv4/IPv6 supported) |
| `proto` | Probe protocol: tcp / udp / icmp |
| `port` | Required for tcp/udp (probing the FAKE-IP's own open ports) |
| `weight` | Penalty multiplier (default 1.0); applied in both filtering and routing |
| `rtt_fallback_ms` | Static fallback latency for $RTT_{FakeIP \to Edge}$; used when measurement is missing |

- Recommended FAKE-IPs: **backbone IPs in the node's region**.
- The Edge periodically health-checks each FAKE-IP (no re-probe within the `fake_ip_check_ttl_s` validity window), sorts by `latency × weight`, and reports the top `fake_ip_max_count`.

## Health Check and Filtering

The Edge runs an independent health check per configured FAKE-IP (5s scan interval):

- **State machine**: `Unknown` (has not succeeded yet; not reportable) → `Valid` / `Invalid` (failed; retried next round).
- **TTL gating**: Valid items are not re-probed within the `fake_ip_check_ttl_s` window; re-probe only after expiry (reducing overhead).
- **Self-reference guard**: a FAKE-IP equal to the local address is skipped with a warning; the comparison strips IPv6 brackets and normalises both sides, so it still matches when self.addr is written as `[2001:db8::1]` while fake_ips[].ip holds the bare IP.
- **Probe protocol**: follows the configured proto (tcp handshake / udp echo / icmp ping), sharing the same probe implementation as clients.
- **Filtered reporting**: Valid items sorted by `latency × weight`, capped at `fake_ip_max_count`; reported at registration via `RegisterPayload.FakeItems`, with full-list `fake_update` messages on list changes.
- **Immediate invalidation reporting**: a Valid → Invalid transition also triggers `fake_update`, so the Center removes dead items immediately instead of keeping clients probing them.
- **Shared FAKE-IP multi-candidate**: when multiple nodes configure the same FAKE-IP, the client probes it once but the bootstrap keeps all candidate nodes and evaluates each one during routing.
- **f2n latency reporting**: measured f2n latencies are reported to the center every 3s via `rtt_report`.

## Routing Calculation

Edge keeps fractional milliseconds through weighting, bandwidth penalties and candidate comparison, while the completion log displays whole milliseconds

The bootstrap node computes total latency per probe item by type and picks the minimum:

- Real items: $RTT_{Total} = RTT_{Client \to Edge} \times weight + RTT_{Edge \to Origin}$
- FAKE items: $RTT_{Total} = (RTT_{Client \to FakeIP} + RTT_{FakeIP \to Edge}) \times weight + RTT_{Edge \to Origin}$

Rules:

- **f2n latency** ($RTT_{FakeIP \to Edge}$): health-check measurement, falling back to the static `rtt_fallback_ms` when missing.
- **Weight** `weight`: the item's configured penalty multiplier (default 1.0; e.g. 1.1 = ×1.1 latency). Real items multiply only the client-side segment; FAKE items multiply the whole front segments; the **Edge→Origin segment carries no weight** (unaffected by FAKE routes).
- **Bandwidth penalty**: warning nodes multiply the final latency by penalty; overloaded nodes are excluded from routing (if all nodes are saturated, fall back to the overloaded node with the lowest latency).
- Weight applies in both filtering and routing: the Edge filters FAKE-IPs for reporting by `latency × weight`, and routing compares using the formulas above.

## Degraded Mode

- When the Edge loses the center connection, it enters degraded mode and continues bootstrapping from the local topology cache.
- The cache file contains the full probe item list (including f2n latencies and weights), so fakeip bootstrapping is unaffected.
- Old cache files (missing the probe-items field) automatically synthesize real items as a fallback, keeping direct behavior intact; a new-mode explicitly empty item list does not fall back to real items.

## Notes and Limitations

- **ICMP permissions**: the probe tries the ping socket first and falls back to the raw socket. The ping socket (udp4/udp6) is implemented by Darwin and Linux alone, where ping_group_range or CAP_NET_RAW governs unprivileged use; the raw socket (ip4:icmp / ip6:ipv6-icmp) works without administrator privileges on Windows and needs CAP_NET_RAW on Linux. An item is treated as unreachable only when both kinds fail, so on Windows the probe reports success over the raw socket without any elevation.
- **FAKE-IPs must be truly reachable**: if a FAKE-IP is intercepted and answered by a local routing layer, client-side RTT≈0 will systematically bias routing toward it.
- **Threat model**: within a single session, an attacker actively probing can still correlate IDs with candidate IPs (probing is itself a measurement); the ID mechanism addresses **cross-session** correlation.
