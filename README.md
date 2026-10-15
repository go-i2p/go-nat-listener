# go-nat-listener

A NAT traversal library for Go that provides standard network interfaces with automatic port mapping and renewal. This library enables applications running behind SOHO routers to accept incoming connections by automatically configuring port forwarding through UPnP and NAT-PMP protocols.

## Features

- **Standard Go Network Interfaces**: Drop-in replacements for `net.Listen` and `net.ListenPacket`
- **Automatic NAT Traversal**: Supports UPnP and NAT-PMP protocols with automatic fallback
- **Port Renewal**: Automatically renews port mappings to maintain connectivity
- **TCP and UDP Support**: Works with both TCP listeners and UDP packet connections
- **External Address Discovery**: Provides access to both internal and external network addresses
- **Structured Logging**: Comprehensive structured logging via `github.com/go-i2p/logger`

## Installation

```bash
go get github.com/go-i2p/go-nat-listener
```

## Requirements

- Go 1.24.5 or later
- Router with UPnP or NAT-PMP support
- Network environment allowing NAT traversal protocols

## Quick Start

> **Note:** This library only supports IPv4 networks. See [Limitations](#limitations) for details.

### TCP Listener

```go
package main

import (
    "fmt"
    "log"
    "net"
    
    "github.com/go-i2p/go-nat-listener"
)

func main() {
    // Create a NAT-traversing TCP listener on port 8080
    listener, err := nattraversal.Listen(8080)
    if err != nil {
        log.Fatal("Failed to create listener:", err)
    }
    defer listener.Close()
    
    fmt.Printf("Listening on %s (external: %s)\n", 
        listener.Addr().(*nattraversal.NATAddr).InternalAddr(),
        listener.Addr().String())
    
    for {
        conn, err := listener.Accept()
        if err != nil {
            log.Printf("Accept error: %v", err)
            continue
        }
        
        go handleConnection(conn)
    }
}

func handleConnection(conn net.Conn) {
    defer conn.Close()
    // Handle the connection...
}
```

### UDP Packet Listener

```go
package main

import (
    "fmt"
    "log"
    "net"
    
    "github.com/go-i2p/go-nat-listener"
)

func main() {
    // Create a NAT-traversing UDP listener on port 9090
    listener, err := nattraversal.ListenPacket(9090)
    if err != nil {
        log.Fatal("Failed to create packet listener:", err)
    }
    defer listener.Close()
    
    fmt.Printf("UDP listening on %s (external: %s)\n",
        listener.Addr().(*nattraversal.NATAddr).InternalAddr(),
        listener.Addr().String())
    
    // Get the underlying PacketConn for reading/writing
    conn := listener.PacketConn()
    
    buffer := make([]byte, 1024)
    for {
        n, addr, err := conn.ReadFrom(buffer)
        if err != nil {
            log.Printf("Read error: %v", err)
            continue
        }
        
        fmt.Printf("Received %d bytes from %s: %s\n", n, addr, string(buffer[:n]))
    }
}
```

### With Context (Timeout/Cancellation)

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"
    
    "github.com/go-i2p/go-nat-listener"
)

func main() {
    // Create a context with a 10-second timeout for NAT discovery
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    
    // Create a NAT-traversing TCP listener with timeout
    listener, err := nattraversal.ListenContext(ctx, 8080)
    if err != nil {
        log.Fatal("Failed to create listener:", err)
    }
    defer listener.Close()
    
    fmt.Printf("Listening on external port: %d\n", listener.ExternalPort())
    
    // Accept connections normally...
}
```

## API Reference

### Core Functions

#### `Listen(port int) (*NATListener, error)`
Creates a TCP listener with NAT traversal on the specified port. Returns a `NATListener` that implements the standard `net.Listener` interface. This is a convenience wrapper around `ListenContext` using `context.Background()`.

#### `ListenContext(ctx context.Context, port int) (*NATListener, error)`
Creates a TCP listener with NAT traversal on the specified port, with context support for cancellation and timeouts. The context can be used to cancel the discovery and mapping operations. Once the listener is created, the context is no longer used - use `Close()` to stop the listener.

#### `ListenPacket(port int) (*NATPacketListener, error)`
Creates a UDP packet listener with NAT traversal on the specified port. Returns a `NATPacketListener` for UDP communication. This is a convenience wrapper around `ListenPacketContext` using `context.Background()`.

#### `ListenPacketContext(ctx context.Context, port int) (*NATPacketListener, error)`
Creates a UDP packet listener with NAT traversal on the specified port, with context support for cancellation and timeouts. The context can be used to cancel the discovery and mapping operations. Once the listener is created, the context is no longer used - use `Close()` to stop the listener.

#### `ListenWithFallback(port int) (*NATListener, error)`
Creates a TCP listener that attempts NAT traversal first, but falls back to a standard `net.Listener` if NAT traversal fails (e.g., when UPnP and NAT-PMP are both unavailable). This is useful when you want your application to work even in environments without NAT support. Use `IsFallback()` to check if fallback mode is active.

#### `ListenWithFallbackContext(ctx context.Context, port int) (*NATListener, error)`
Creates a TCP listener with fallback support and context for cancellation/timeouts. The context bounds NAT discovery and mapping only: if the deadline expires during discovery, the plain fallback bind still proceeds, because a local bind needs no NAT budget. An explicit cancellation is honoured and returns an error.

#### `ListenPacketWithFallback(port int) (*NATPacketListener, error)`
Creates a UDP packet listener that attempts NAT traversal first, but falls back to a standard `net.PacketConn` if NAT traversal fails. Use `IsFallback()` to check if fallback mode is active.

#### `ListenPacketWithFallbackContext(ctx context.Context, port int) (*NATPacketListener, error)`
Creates a UDP packet listener with fallback support and context for cancellation/timeouts. As with `ListenWithFallbackContext`, an expired discovery deadline does not suppress the fallback bind; an explicit cancellation does.

### Types

#### `NATListener`
Implements `net.Listener` with automatic NAT traversal support:
- `Accept() (net.Conn, error)` - Accepts incoming connections
- `Close() error` - Closes the listener and stops port renewal
- `Addr() net.Addr` - Returns the NAT-aware address
- `ExternalPort() int` - Returns the external port number assigned by the NAT device (same as internal port in fallback mode)
- `IsFallback() bool` - Returns true if NAT traversal failed and the listener is using a standard `net.Listener` without NAT hole-punching

#### `NATPacketListener`
Provides UDP packet listening with NAT traversal:
- `Accept() (net.PacketConn, error)` - Returns the underlying packet connection. Unlike TCP's `Accept()` which blocks for new connections, this returns the same cached `NATPacketConn` instance each time (UDP is connectionless). Prefer using `PacketConn()` for direct access.
- `Close() error` - Closes the listener and stops port renewal
- `Addr() net.Addr` - Returns the NAT-aware address
- `PacketConn() net.PacketConn` - Direct access to the packet connection
- `ExternalPort() int` - Returns the external port number assigned by the NAT device (same as internal port in fallback mode)
- `IsFallback() bool` - Returns true if NAT traversal failed and the listener is using a standard `net.PacketConn` without NAT hole-punching

#### `NATAddr`
Network address with NAT traversal information:
- `Network() string` - Returns the network type (tcp/udp)
- `String() string` - Returns the external address (same as `ExternalAddr()`)
- `InternalAddr() string` - Returns the internal network address
- `ExternalAddr() string` - Returns the external network address

> **Note:** `String()` returns the external address to satisfy the `net.Addr` interface, making `NATAddr` work seamlessly with code expecting standard network addresses.

#### `NATConn`
Wraps `net.Conn` with NAT-aware addressing:
- `LocalAddr() net.Addr` - Returns NAT-aware local address
- `RemoteAddr() net.Addr` - Returns remote address
- Embeds `net.Conn` for all standard connection operations

## How It Works

1. **Port Mapping**: When creating a listener, the library attempts to create a port mapping on your router using UPnP first, then falls back to NAT-PMP
2. **External IP Discovery**: Retrieves your router's external IP address
3. **Address Management**: Provides both internal (LAN) and external (WAN) addresses
4. **Automatic Renewal**: Continuously renews port mappings to prevent expiration
5. **Standard Interfaces**: Exposes familiar Go network interfaces for easy integration

## Supported Protocols

- **UPnP (Universal Plug and Play)**: Primary protocol for automatic port forwarding
- **NAT-PMP (NAT Port Mapping Protocol)**: Fallback protocol for routers that don't support UPnP

## Error Handling

The library provides descriptive error messages for common failure scenarios:
- No NAT traversal protocols available
- Port mapping failures
- External IP discovery issues
- Network connectivity problems

Example error handling:

The simplest approach is to use the built-in fallback functions:

```go
// ListenWithFallback automatically falls back to a standard listener
// if NAT traversal fails - no manual error handling needed!
listener, err := nattraversal.ListenWithFallback(8080)
if err != nil {
    log.Fatal("Failed to create listener:", err)
}
defer listener.Close()

if listener.IsFallback() {
    log.Println("Running in fallback mode (no NAT traversal)")
} else {
    log.Printf("Listening on external address: %s", listener.Addr())
}

for {
    conn, err := listener.Accept()
    if err != nil {
        log.Printf("Accept error: %v", err)
        continue
    }
    go handleConnection(conn)
}
```

For more control, you can handle errors manually:

```go
listener, err := nattraversal.Listen(8080)
if err != nil {
    log.Printf("NAT traversal failed: %v", err)
    // Fall back to local-only listener
    // Note: fallbackListener is net.Listener, not *NATListener
    fallbackListener, err := net.Listen("tcp", ":8080")
    if err != nil {
        log.Fatal("All listener creation failed:", err)
    }
    // Use the fallback listener directly (it implements net.Listener)
    defer fallbackListener.Close()
    for {
        conn, err := fallbackListener.Accept()
        if err != nil {
            log.Printf("Accept error: %v", err)
            continue
        }
        go handleConnection(conn)
    }
}
// Use NAT listener normally
defer listener.Close()
for {
    conn, err := listener.Accept()
    if err != nil {
        log.Printf("Accept error: %v", err)
        continue
    }
    go handleConnection(conn)
}
```

Alternatively, use the `net.Listener` interface for unified handling:

```go
var listener net.Listener
var err error

natListener, err := nattraversal.Listen(8080)
if err != nil {
    log.Printf("NAT traversal failed: %v, falling back to local listener", err)
    listener, err = net.Listen("tcp", ":8080")
    if err != nil {
        log.Fatal("All listener creation failed:", err)
    }
} else {
    listener = natListener
    log.Printf("Listening on external address: %s", natListener.Addr())
}
defer listener.Close()

for {
    conn, err := listener.Accept()
    if err != nil {
        log.Printf("Accept error: %v", err)
        continue
    }
    go handleConnection(conn)
}
```

## Limitations

- **IPv4 only**: This library only supports IPv4 networks. IPv6 environments are not supported due to NAT-PMP protocol limitations and gateway discovery mechanisms that rely on IPv4 addressing
- Requires router support for UPnP or NAT-PMP protocols
- May not work with symmetric NAT configurations
- Firewall settings may block automatic port mapping
- Some corporate/restricted networks disable these protocols

## Dependencies

- `github.com/huin/goupnp` - UPnP protocol implementation
- `github.com/jackpal/go-nat-pmp` - NAT-PMP protocol implementation
- `github.com/go-i2p/logger` - Structured logging

## Logging

This library uses [`github.com/go-i2p/logger`](https://github.com/go-i2p/logger) for structured logging throughout. Logging is controlled entirely via environment variables — no code changes are needed.

### Environment Variables

| Variable | Values | Description |
|----------|--------|-------------|
| `DEBUG_I2P` | `debug`, `warn`, `error` | Sets log level (default: off) |
| `WARNFAIL_I2P` | any non-empty value | Causes all warnings and errors to call `log.Fatal` (developer fast-fail mode) |

### Usage Examples

```bash
# Run with no logs (default)
go run main.go

# Run with debug-level logs (shows all NAT discovery steps)
DEBUG_I2P=debug go run main.go

# Run with only warnings and errors
DEBUG_I2P=warn go run main.go

# Run tests with logging enabled
DEBUG_I2P=debug go test ./...

# Developer mode: fail immediately on any warning or error
WARNFAIL_I2P=true DEBUG_I2P=debug go test ./...
```

## License

See [LICENSE](LICENSE) file for details.

## Contributing

Contributions are welcome! Please ensure that:
- Code follows Go conventions and idioms
- Tests are included for new functionality
- Documentation is updated accordingly
- Changes maintain compatibility with existing APIs

