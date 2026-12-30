# OptiRoute Technical Design Document

This document is intended to help developers and Coding Agents establish a comprehensive understanding of the system before modifying the code.

It breaks down the main functions by package and file, and describes the data flow, state machines, concurrency model, and security boundaries.

## 1. Overall Architecture

OptiRoute is a distributed four-tier reverse proxy system written in Go. It consists of four roles:

* `center`: Control plane, responsible for Edge management, topology, `shared_secret` rotation, and registration rate limiting
* `edge`: Data plane, responsible for bootstrapping, probing, route selection, V2 Token verification, and L4 forwarding
* `client`: User-side Client Agent, responsible for local ingress, probing, and transparent forwarding
* `server`: Origin-side Server Agent, responsible for ingress authentication, PPv2 parsing, and upstream forwarding

Overall data flow:

```text
Client -> Client Agent -> Bootstrap Edge -> Target Edge -> Server Agent -> Upstream
                              |
                            Center (Control Plane)
```

## 2. Module Dependencies

```text
main
  -> config, i18n
  -> center | edge | agent
  -> logx
edge
  -> auth, protocol, util, config, logx, i18n
center
  -> auth, protocol, util, config, logx, i18n
agent
  -> protocol, util, config, logx, i18n
auth
  -> logx, i18n
config
  -> i18n
protocol
  -> (no internal dependencies, pure message definitions)
i18n
  -> (no internal dependencies, pure catalogue and tag parsing)
logx
  -> i18n (its tests additionally reference go-logger as a reference implementation)
```

Dependency direction remains one-way: `protocol`, `i18n` and `util` are the lowest-level packages, `logx` and `auth` sit above `i18n`, while business-layer packages depend on them.

`logx` is the shared logging exit for every package: a caller only queues a record in a bounded in-memory queue that a dedicated writer goroutine flushes, so a blocked standard output cannot stall the caller. Rendering is done by `logx` itself, and the format is compared field by field against the real output of go-logger under the configuration of `main.initLogger` as a golden reference (see `src/logx/format_test.go`).

`i18n` holds the language tag parser and the message catalogue. The copy lives in one JSON file per language under `i18n/locales` and is embedded into the binary, while every package that produces user-visible text declares its own keys as exported constants in its own `keys.go`, so a key at a call site is checked at compile time. Application code logs through `logx.Debugf`, `logx.Infof`, `logx.Warnf` and `logx.Errorf`, which take a key instead of a message, and `config` builds its errors through `config.errf`; both look the text up after the level or validation check, so a message below the current level costs no lookup and no formatting.

## 3. Core Flows

### 3.1 Edge Startup

1. Load and validate configuration
2. Create `Monitor`, `BandwidthTracker`, `FakeIPManager`, `CenterClient`, and `TopoCache`
3. Connect to Center and wait for the registration result
4. After successful registration, start the probe port and business port
5. If registration fails and the configuration permits it, enter degraded mode

### 3.2 Client Access

1. Client Agent connects to the configured Bootstrap Edge
2. Sends a 16-byte Magic to trigger the bootstrap flow
3. Bootstrap Edge sends a probe list (real items + FAKE items, shuffled together)
4. Client Agent probes all items concurrently and reports RTTs for successful items
5. Bootstrap Edge calculates the end-to-end RTT and selects the optimal node
6. Bootstrap Edge issues a V2 Route Token
7. Client Agent connects to the Target Edge business port and carries the Token
8. Target Edge verifies the Token, nonce, and optional client IP; after successful verification, it transparently forwards the connection
9. Edge writes the data-plane secret and PPv2 header to the Server Agent
10. Server Agent validates the secret, parses PPv2, sends an acknowledgment frame, connects to the upstream, and transparently forwards traffic

### 3.3 Token Issuance and Verification

The Token format is `v2:<base64url(json)>`. The JSON contains:

* `v`: version
* `target`: target Edge UUID
* `issuer`: issuing Edge UUID
* `client_ip`: client IP
* `nonce`: one-time random value
* `ts`: Unix timestamp
* `hmac`: HMAC-SHA256 calculated over all fields except `hmac`

The verifier is the Target Edge. After signature verification succeeds, the Target Edge must also check the nonce to prevent replay attacks.

### 3.4 Center Registration

1. Edge establishes a WS connection using `Authorization: Bearer <hex(center_secret)>`
2. Edge sends `register`
3. Center validates the registration data
4. Center checks Edge capacity and the registration frequency for the given UUID
5. Successful registration: return `ok:true` and push the current `shared_secret`
6. Failed registration: return `ok:false` with a `reason`; Edge decides whether to stop reconnecting according to its configuration

## 4. Package-Level Breakdown

### 4.1 config

Responsibility: configuration loading, default values, and validation

Core types:

* `Config`
* `SelfConfig`
* `RemoteConfig`
* `FakeIPConfig`

Core functions:

| Function                 | Description                                                    |
| ------------------------ | -------------------------------------------------------------- |
| `Load`                   | Load configuration from `--config-path` or `--config-base64`   |
| `parse`                  | Parse JSON and apply defaults                                  |
| `defaults`               | Populate default values and trim UUIDs                         |
| `Validate`               | Validate role-specific completeness                            |
| `validateCommonNumerics` | Validate numeric ranges                                        |
| `validateSecretField`    | Validate secret length and required fields                     |
| `validatePortRange`      | Validate that ports are in the range 1-65535                   |
| `validateAddr`           | Validate IP addresses, domain names, and IPv6 bracket notation |

### 4.2 protocol

Responsibility: control-plane messages, Magic, and PPv2

Files:

* `message.go`: Envelope and all payload types
* `magic.go`: Bootstrap Magic detection
* `proxy_protocol.go`: PPv2 construction and parsing

Core functions:

| Function                     | Description                                                                |
| ---------------------------- | -------------------------------------------------------------------------- |
| `NodeInfo.EffectiveItems`    | Distinguish a legacy cached `nil` value from an empty list in the new mode |
| `ProbeItemInfo.EffectiveRTT` | Prefer measured RTT, with fallback to the configured value                 |
| `IsMagic` / `IsMagicPrefix`  | Perform initial filtering and complete detection of bootstrap connections  |
| `BuildPPv2Header`            | Automatically select the IPv4 or IPv6 header format                        |
| `ParsePPv2Header`            | Validate the signature, address family, and length                         |

### 4.3 auth

Responsibility: `shared_secret` management, V2 Route Tokens, and Header authentication

Core functions:

| Function                 | Description                                                       |
| ------------------------ | ----------------------------------------------------------------- |
| `NewAuthManager`         | Initialize keys and the nonce cache                               |
| `UpdateSecret`           | Update the secret only when the version number strictly increases |
| `ResetVersion`           | Reset the version baseline when a new connection is established   |
| `GenerateRouteToken`     | Issue a V2 Token                                                  |
| `VerifyRouteToken`       | Verify the signature, time window, IP, and nonce                  |
| `markNonceUsed`          | Prevent nonce replay                                              |
| `BuildCommSecretHeader`  | Construct the Authorization Header                                |
| `VerifyCommSecretHeader` | Verify the Header using constant-time comparison                  |

### 4.4 util

Responsibility: common networking utilities

Files:

* `addr.go`: IPv4/IPv6/domain host-port joining
* `framing.go`: frame read/write and write timeouts
* `WriteFrame` submits the length and payload via `net.Buffers` so TCP can use vectored I/O without copying the payload into a combined frame
* The writer pool reuses the header and slice descriptors and clears payload references on both success and failure
* `probe.go`: TCP/UDP/ICMP probing
* `relay.go` forwards data returned alongside EOF and counts bytes actually written, including partial writes
* Each direction borrows a 32 KiB buffer from a shared pool and returns it when forwarding ends
* With idle checks disabled, the relay skips activity timestamps and the idle monitor channel

Core functions:

| Function                                       | Description                                                    |
| ---------------------------------------------- | -------------------------------------------------------------- |
| `JoinHostPort`                                 | Join a host and port                                           |
| `WriteFrame` / `ReadFrame`                     | 4-byte length-prefixed framing                                 |
| `WriteWithDeadline` / `WriteFrameWithDeadline` | Write with a timeout                                           |
| `ProbeTCP`                                     | Measure TCP handshake RTT                                      |
| `ProbeUDPEcho`                                 | Perform UDP random-payload echo probing                        |
| `ProbeICMP`                                    | Perform ICMP echo probing over the ping socket first and the raw socket second, validating the payload; on the ping socket the kernel rewrites the ID and only the payload and peer address identify the reply |
| `Relay` / `RelayWithIdle`                      | Bidirectional transparent forwarding with half-close semantics; idleness is judged per connection, so the connections close only once both directions are silent, and each write direction carries a deadline of the same threshold |
| `NewRateLimiter` / `Allow`                     | Per-key fixed-window rate limiting; evicts the earliest key when the table is full and holds no expired key |
| `NewSemaphore` / `TryAcquire` / `Release`      | Concurrency gate; a non-positive capacity means unlimited concurrency |

### 4.5 center

Responsibility: control-plane authority

File: `center.go`

Core functions:

| Function                                            | Description                                                    |
| --------------------------------------------------- | -------------------------------------------------------------- |
| `Start`                                             | HTTP/WS service entry point                                    |
| `rotateSecret`                                      | Generate and broadcast a new `shared_secret`                   |
| `handleEdge`                                        | WS read loop, ping handling, and timeouts                      |
| `handleRegister`                                    | Process Edge registration                                      |
| `normalizeAndValidateRegister`                      | Validate and normalize registration data                       |
| `allowRegister`                                     | Enforce registration frequency limits per UUID                 |
| `sendRegisterReject`                                | Directly send the registration rejection reason                |
| `handleTopoQuery`                                   | Build and send topology information                            |
| `buildItems`                                        | Build real/FAKE probe items according to the configured mode   |
| `broadcastSecret`                                   | Push the new secret to all Edges                               |
| `sendMsg`                                           | Write to the outbound queue; disconnect when the queue is full |
| `unregisterByConn`                                  | Clean up on disconnection                                      |
| `removeEdgeFromServerRecords`                       | Remove the Edge from Server records                            |
| `handleFakeUpdate`                                  | Update the FAKE-IP list and clear stale RTT values             |
| `apiAuth` / `handleAPIVersion` / `handleAPIClients` | Public API endpoints                                           |

### 4.6 edge

Responsibility: data plane and bootstrap plane

The package contains multiple files, organized by responsibility:

#### edge.go: CenterClient

| Function                | Description                                                                                     |
| ----------------------- | ----------------------------------------------------------------------------------------------- |
| `Connect`               | Establish the WS connection, initialize the registration wait state, and start background loops |
| `readLoop` / `dispatch` | Receive and dispatch control-plane messages                                                     |
| `sendMsg`               | Concurrency-safe outbound queueing                                                              |
| `WaitRegistration`      | Wait for the registration result                                                                |
| `Disconnect`            | Safely close the connection and reset the channel                                               |
| `reconnectLoop`         | Reconnect after disconnection, stopping when the Center has rejected the registration and `stop_reconnect_on_reject` is true |

#### node.go: Node Lifecycle

After binding the business port, Edge starts its probe listener and the origin monitor before entering the accept loop.
Cancellation closes idle listeners and interrupts the monitor's pending dial so shutdown does not depend on incoming traffic.
The monitor updates the sample window and link status under one lock.
Each tick consumes at most one recent successful origin dial, measuring only TCP establishment before authentication and PPv2.
Missing, failed, expired or slow dials trigger an active probe, so idle sessions still get fresh measurements.

| Function              | Description                                    |
| --------------------- | ---------------------------------------------- |
| `NewNode`             | Initialize the Node and handshake rate limiter |
| `Start`               | Start all child components                     |
| `backgroundReconnect` | Background reconnection in degraded mode       |
| `ccClient`            | Concurrency-safe accessor for `CenterClient`   |

#### bootstrap.go: Bootstrap and Handshake

Each connection generates fresh probe codes, shuffles its own list and validates the reported RTTs against its original topology snapshot.
Edge scans the reachable candidates once, tracking the lowest eligible and overloaded scores separately and using the overloaded result only if no eligible route exists.

| Function                                   | Description                                                          |
| ------------------------------------------ | -------------------------------------------------------------------- |
| `runBusinessServer`                        | Accept on the bound business port and reserve handshake capacity     |
| `classifyConnection`                       | Distinguish bootstrap connections from business connections          |
| `handleBootstrap`                          | Send the probe list, read results, select a route, and issue a Token |
| `newProbeCode`                             | Generate a one-time probe code                                       |
| `util.NewRateLimiter` (`Node.bootstrapLimiter`) | Per-IP bootstrap rate limiting, reusing util                   |
| `tryAcquireHandshake` / `releaseHandshake` | Handshake concurrency gate                                           |

#### business.go: Business Access

| Function                    | Description                                                                                            |
| --------------------------- | ------------------------------------------------------------------------------------------------------ |
| `readFirstPacketWithPrefix` | Parse the first frame when part of the frame has already been read                                     |
| `handleBusiness`            | Verify the Token, release handshake capacity, connect to the origin, and transparently forward traffic |

#### fakeip.go: FAKE-IP Health Checks

| Function                 | Description                                                |
| ------------------------ | ---------------------------------------------------------- |
| `NewFakeIPManager`       | Initialize FAKE-IP state                                   |
| `checkDue` / `checkItem` | Perform periodic health checks                             |
| `notifyChanged`          | Report state changes to Center                             |
| `Selected`               | Filter and sort candidates                                 |
| `FakeRTTs`               | Return f2n latency values                                  |
| `effRTT`                 | Prefer measured RTT, with fallback to the configured value |

#### topo_cache.go: Topology Cache

The first bootstrap after a topology update or disk load groups probe items by IP, protocol and port outside the cache lock.
Concurrent handshakes share these read-only groups until the next snapshot, while codes, measurements and route decisions stay local to each handshake.

| Function               | Description                                                        |
| ---------------------- | ------------------------------------------------------------------ |
| `NewTopoCache`         | Start the asynchronous disk-write goroutine                        |
| `Update` / `SetSecret` | Update in-memory state and persist asynchronously                  |
| `SaveToFile`           | Synchronously perform an atomic write with file permissions `0600` |
| `Close`                | Flush pending writes and stop the disk-write goroutine             |
| `LoadFromFile`         | Load the cache and enter degraded mode                             |

#### monitor.go / bandwidth.go / probe.go

* `monitor.go`: origin connectivity RTT and packet-loss windows, deriving a link status of stable or unstable from the loss rate and writing one log line on a transition, at least 30 seconds apart; the status goes out with rtt_report for observation and takes no part in route selection
* `bandwidth.go`: per-second bandwidth sampling and state determination
* `probe.go`: externally accessible probe service, including TCP accept-close and UDP echo

### 4.7 agent

#### client.go: Client Agent

| Function           | Description                                             |
| ------------------ | ------------------------------------------------------- |
| `Start`            | Listen on the local port, passing the per-source IP limit and the concurrency gate before accepting |
| `handleLocalConn`  | Execute the access flow for each local connection and return the concurrency slot when it ends |
| `doAccessFlow`     | Bootstrap + probing + redirection + business connection |
| `probeItems`       | Probe all items concurrently                            |
| `probeOne`         | Probe a single protocol; TCP/UDP may fall back to ICMP  |
| `connectWithToken` | Connect to the Target Edge with the Token               |

#### server.go: Server Agent

| Function                                   | Description                                                                          |
| ------------------------------------------ | ------------------------------------------------------------------------------------ |
| `Start`                                    | Listen for Edge connections, confirming the data-plane secret is 32 bytes long before it listens |
| `tryAcquireHandshake` / `releaseHandshake` | Authentication-stage concurrency gate                                                |
| `handleEdgeConn`                           | Validate the secret, send ACK, parse PPv2, and transparently forward to the upstream |
| `util.NewRateLimiter` (`ServerAgent.authLimiter`) | Per-IP pre-authentication rate limiting, reusing util          |

### 4.8 logx

Responsibility: the bounded asynchronous logging exit

Files: `logx.go` (logger and rendering), `messages.go` (the queue-full notice key), `logx_test.go` (the asynchronous behaviour contract), `format_test.go` (the golden format comparison against go-logger), `i18n_test.go` (the keyed methods)

| Function                       | Description                                                                                |
| ------------------------------ | ------------------------------------------------------------------------------------------ |
| `Init`                         | Initialise the package-level logger from log_level and disable_log                          |
| `Debugf` / `Infof` / `Warnf` / `Errorf` | Queue one catalogue message after the level check, so a filtered call touches no catalogue entry |
| `Debug` / `Info` / `Warn` / `Error` | Queue one record of ready-made text, dropping and counting it instead of blocking the caller when the queue is full |
| `Flush`                        | Wait for the records already queued to be written, for at most 2 seconds                   |
| `ParseLevel`                   | Turn a level name into a Level, reporting false for an unknown name so Init falls back to info |
| `render`                       | Build one complete line in the format go-logger produces under the configuration of main.initLogger |
| `Dropped` / `QueueLen`         | Observe the drop count and the queue length                                                 |

The `*f` methods collect the call site in their own frame rather than in a helper, which keeps the debug call site naming the caller after the asynchronous rewrite.

### 4.9 i18n

Responsibility: language tag parsing and the message catalogue

Files: `i18n.go` (tag parsing and the current language), `catalog.go` (loading, lookup and formatting), `locales/*.json` (the copy, one file per language), `i18n_test.go`, `catalog_test.go`

| Function / Type | Description |
| --------------- | ----------- |
| `Parse` | Resolve a BCP 47 tag of the `language[-Script][-REGION]` form into a supported language, reporting false for a malformed tag and for a well-formed tag outside what this version supports |
| `Set` / `Current` | Read and write the current language, with `Set` falling back to the default when handed an unsupported value |
| `Supported` / `Default` | List the supported languages and give the default used when none is set |
| `Load` | Read every embedded language file and assemble the catalogue, reporting a duplicate key, an empty text and a malformed structure rather than silently keeping the last value |
| `Text` / `T` | Render one key in a given language or in the current language, returning a `!key!` marker for an unregistered key so missing text is visible in the output |
| `Keys` / `Lookup` / `Entry.All` / `Entry.Note` | Read the catalogue, used by the cross-package gate |

**Where the copy lives.** The translation of a message is a JSON entry under `locales`, one file per language, and the file name is the language tag:

```json
{
  "util.frame_too_large": {
    "text": "frame too large: %d",
    "note": "待写入帧超过 MaxFrameSize；检查在写头部之前完成，因此连接上不留下任何字节"
  }
}
```

`text` is the message, an unfilled format string so that `%w` still reaches `fmt.Errorf`. `note` states the condition under which the message is emitted and what its arguments are, and it is written in English in every language file, taking the English comment above the key constant as its single source: JSON carries comments of no kind, so that field is where the explanation lives, and keeping it in one language means one place to update instead of three that can drift apart. The gate requires it to be non-empty.

**Where the keys live.** Keys stay Go constants declared by each package in its own `keys.go`, so a key at a call site is checked at compile time. The JSON holds no key that a package does not declare, and a package declares no key that the JSON lacks; the gate enforces both directions, because either gap would surface only at run time as a `!key!` marker.

**Adding a language** takes one file under `locales` plus one entry in the supported list, and no change to the lookup path, which reads a table keyed by `Lang` rather than positional fields. Adding a message takes one JSON entry plus one constant.

**Loading** uses `go:embed`, so the binary carries its own copy, start-up reads no external file and no platform-specific path handling is involved. Loading runs once in `init`; the catalogue is only read afterwards. A load failure panics, because it means a language file carried by the binary is broken and running on with a partly empty catalogue would only write `!key!` markers into the log. That one notice is a plain English literal rather than a catalogue entry: it reports a build defect, and rendering it would need the very catalogue that failed to load.

Tag resolution: `en` and any English region or script resolve to `en-US`; `zh` with an explicit script uses that script; otherwise the region decides, so `zh-CN`, `zh-SG`, `zh-MY` and a bare `zh` resolve to `zh-Hans` while `zh-TW`, `zh-HK` and `zh-MO` resolve to `zh-Hant`. A single-character subtag starts an extension whose subtags are discarded, and a variant subtag is outside the recognised form and takes the fallback path.

The cross-package gate `src/i18n_catalog_test.go` lives in `package main` because it has to walk the sources from the module root, and it checks that the three language files carry the same key set, that every entry has all three languages with non-empty copy and a non-empty note, that the verb sequence agrees across the languages, that no key repeats inside one file, that the declared keys and the entries correspond one to one, that a key's prefix matches its package directory, that no non-test source keeps inline copy, that no log call bypasses the catalogue, that no string literal stands in for a key, and that `logx` is imported under no alias.

### 4.10 main

* `main`: Settle the language, load the configuration, validate it, initialise logging and start the configured role, flushing the log queue before exit
* Logging initialisation calls `logx.Init` and rendering belongs to logx, so main no longer configures the logging library
* `resolveLang`: Turn the effective tag into a supported language, returning a notice for an unsupported one; the notice is rendered in the default language so that its value does not depend on call order
* The language is settled before the configuration is validated, which puts validation failures in the selected language, while a configuration load failure can only use `--lang` because `self.lang` is not readable at that point

## 5. Key Data Structures

| Structure                  | Location | Description                                       |
| -------------------------- | -------- | ------------------------------------------------- |
| `Config`                   | config   | Main entry point for all configuration            |
| `Envelope`                 | protocol | Control-plane message envelope                    |
| `NodeInfo`                 | protocol | Individual node in the topology                   |
| `ProbeItemInfo`            | protocol | Probe item on the trusted center-to-edge channel, carrying the internal `IsReal` type mark |
| `ProbeItem` / `ProbeResult` | protocol | The probe item and the result a client sees, without `IsReal`, so a client cannot tell a real item from a FAKE one by its fields |
| `routeTokenClaims` / `routeTokenEnvelope` | auth     | Internal structures used by the V2 Token          |
| `CenterServer`             | center   | Center state                                      |
| `EdgeRecord`               | center   | Online state of an individual Edge                |
| `Node`                     | edge     | Edge runtime state                                |
| `CenterClient`             | edge     | Client used by an Edge to communicate with Center |
| `TopoCache`                | edge     | Cached topology and secret                        |
| `FakeIPManager`            | edge     | FAKE-IP state machine                             |

## 6. Concurrency and Security Boundaries

* Center is the sole authority for `shared_secret`
* Edge is part of the data plane and does not trust client-provided probe results
* WS control-plane connections enforce read limits and disconnect when the outbound queue is full
* All public-facing entry points have a handshake concurrency gate and per-IP rate limiting
* Tokens are bound to `target`, `issuer`, `client_ip`, `nonce`, and `ts`
* The nonce replay-prevention cache is in local memory and is cleared on process restart
* Secrets must not appear in URL query parameters
* Cache files use permissions `0600`, and asynchronous disk writes prevent the control plane from being blocked
* Log records go out asynchronously through a bounded queue: the queue holds 4096 records and a full one drops and counts rather than blocking the caller, so a blocked output cannot reach a data-plane goroutine; the queue is flushed before exit, while records still queued at a crash are lost

## 7. Testing Strategy

* Unit tests are colocated with each package in `*_test.go`
* Network tests use the local loopback interface or `net.Pipe`; blocking operations without timeouts are prohibited
* Concurrency-related tests must pass with `-race`
* Windows compatibility is validated through cross-compilation
* Any new feature must be accompanied by corresponding tests and updates to the technical documentation
