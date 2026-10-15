package nattraversal

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-i2p/logger"
)

// createTCPMapping establishes a TCP port mapping.
// Moved from: listener.go
func createTCPMapping(port int) (PortMapper, int, error) {
	return createTCPMappingContext(context.Background(), port)
}

// createTCPMappingContext establishes a TCP port mapping with context support.
// The context is checked before and after the discovery and mapping operations.
func createTCPMappingContext(ctx context.Context, port int) (PortMapper, int, error) {
	log.WithField("port", port).Debug("creating TCP port mapping")

	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}

	mapper, err := NewPortMapperContext(ctx)
	if err != nil {
		log.WithError(err).WithField("port", port).Error("failed to create port mapper for TCP")
		return nil, 0, err
	}

	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}

	externalPort, err := mapper.MapPort("TCP", port, mappingDuration)
	if err != nil {
		log.WithError(err).WithFields(logger.Fields{
			"port":     port,
			"protocol": "TCP",
		}).Error("TCP port mapping failed")
		return nil, 0, err
	}

	log.WithFields(logger.Fields{
		"internalPort": port,
		"externalPort": externalPort,
		"protocol":     "TCP",
	}).Debug("TCP port mapping established")
	return mapper, externalPort, nil
}

// createUDPMapping establishes a UDP port mapping.
// Moved from: packetlistener.go
func createUDPMapping(port int) (PortMapper, int, error) {
	return createUDPMappingContext(context.Background(), port)
}

// createUDPMappingContext establishes a UDP port mapping with context support.
// The context is checked before and after the discovery and mapping operations.
func createUDPMappingContext(ctx context.Context, port int) (PortMapper, int, error) {
	log.WithField("port", port).Debug("creating UDP port mapping")

	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}

	mapper, err := NewPortMapperContext(ctx)
	if err != nil {
		log.WithError(err).WithField("port", port).Error("failed to create port mapper for UDP")
		return nil, 0, err
	}

	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}

	externalPort, err := mapper.MapPort("UDP", port, mappingDuration)
	if err != nil {
		log.WithError(err).WithFields(logger.Fields{
			"port":     port,
			"protocol": "UDP",
		}).Error("UDP port mapping failed")
		return nil, 0, err
	}

	log.WithFields(logger.Fields{
		"internalPort": port,
		"externalPort": externalPort,
		"protocol":     "UDP",
	}).Debug("UDP port mapping established")
	return mapper, externalPort, nil
}

// Gateway discovery functions have been moved to platform-specific files:
// - gateway.go: discoverGateway() and discoverGatewayFallback() (cross-platform)
// - gateway_linux.go: readDefaultGateway() using /proc/net/route
// - gateway_bsd.go: readDefaultGateway() using netstat (macOS, FreeBSD, OpenBSD, etc.)
// - gateway_windows.go: readDefaultGateway() using route print
// - gateway_other.go: stub for other platforms (uses fallback)

// fallbackAllowed reports whether the plain (no-NAT) fallback bind may proceed
// after a NAT traversal attempt has already failed.
//
// The context passed to the Listen*WithFallbackContext functions bounds NAT
// discovery and mapping only. A missed deadline therefore says nothing about
// the fallback, which is an instantaneous local bind that needs no NAT budget:
// refusing it turns a slow or unreachable gateway into a hard failure and makes
// the fallback unreachable on exactly the hosts that need it most.
//
// An explicit cancellation is different and is honoured — the caller asked us to
// stop. The error text is kept stable ("context cancelled after NAT attempt")
// because callers classify transport failures by substring.
func fallbackAllowed(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("context cancelled after NAT attempt: %w", ctx.Err())
	}
	return nil
}
