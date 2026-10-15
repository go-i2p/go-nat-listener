package nattraversal

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

// Tests for the interaction between the NAT discovery context and the plain
// fallback bind.
//
// The context passed to Listen*WithFallbackContext bounds NAT discovery and
// mapping only. Once discovery has failed, the fallback is an instantaneous
// local bind that needs no NAT budget, so an expired discovery deadline must
// not suppress it. Before that fix the fallback was gated on ctx.Err(), which
// turned a slow or unreachable gateway into a hard failure: callers that set a
// short NATTimeout watched discovery consume the whole budget and then had
// their own fallback refused with "context cancelled after NAT attempt".

// errNoGateway simulates a host with no usable UPnP/NAT-PMP mapping.
var errNoGateway = errors.New("no NAT gateway available")

// forceNATFailure makes the NAT traversal attempt fail with err, so the
// fallback path is taken deterministically regardless of the host's gateway.
func forceNATFailure(t *testing.T, err error) {
	t.Helper()
	installNATFailure(t, err, 0)
}

// installNATFailure fails the NAT attempt after burn, so a caller with a
// deadline shorter than burn sees the real-world shape of the bug: the context
// is alive when the call starts, discovery consumes the whole budget, and only
// then is the fallback considered. A context that is already expired at call
// time is a different path, rejected by the pre-start check.
func installNATFailure(t *testing.T, err error, burn time.Duration) {
	t.Helper()

	origTCP := listenWithNAT
	origUDP := listenPacketWithNAT
	t.Cleanup(func() {
		listenWithNAT = origTCP
		listenPacketWithNAT = origUDP
	})

	listenWithNAT = func(ctx context.Context, _ int) (*NATListener, error) {
		if burn > 0 {
			time.Sleep(burn)
		}
		_ = ctx
		return nil, err
	}
	listenPacketWithNAT = func(ctx context.Context, _ int) (*NATPacketListener, error) {
		if burn > 0 {
			time.Sleep(burn)
		}
		_ = ctx
		return nil, err
	}
}

// deadlineThatExpiresDuringDiscovery returns a context whose deadline is
// already past by the time the (stubbed) NAT attempt returns, while still being
// alive at the start of the call.
func deadlineThatExpiresDuringDiscovery(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	t.Cleanup(cancel)
	return ctx
}

func TestFallbackAllowed(t *testing.T) {
	t.Run("live context allows fallback", func(t *testing.T) {
		if err := fallbackAllowed(context.Background()); err != nil {
			t.Errorf("fallbackAllowed() = %v, want nil", err)
		}
	})

	// A missed deadline says nothing about the fallback bind, so it must allow it.
	t.Run("expired deadline allows fallback", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
		t.Cleanup(cancel)
		time.Sleep(2 * time.Millisecond)
		if err := fallbackAllowed(ctx); err != nil {
			t.Errorf("fallbackAllowed() = %v, want nil: an expired discovery "+
				"deadline must not suppress a plain local bind", err)
		}
	})

	// Cancellation is a request to stop, and must be honoured.
	t.Run("explicit cancellation blocks fallback", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := fallbackAllowed(ctx); err == nil {
			t.Error("fallbackAllowed() = nil, want error for an explicitly cancelled context")
		}
	})
}

// TestFallbackAllowed_ErrorMessageStable pins the error text: go-i2p classifies
// transport failures by substring ("context cancelled"), so a wording change
// here would silently reclassify router failures and alter peer cooldowns.
func TestFallbackAllowed_ErrorMessageStable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := fallbackAllowed(ctx)
	if err == nil {
		t.Fatal("expected an error for an explicitly cancelled context")
	}
	if !strings.Contains(err.Error(), "context cancelled") {
		t.Errorf("error text = %q, want it to contain %q", err.Error(), "context cancelled")
	}
	if !errors.Is(err, context.Canceled) {
		t.Error("the error must wrap context.Canceled so errors.Is keeps working")
	}
}

func TestListenWithFallbackContext_DeadlineExpiredStillFallsBack(t *testing.T) {
	installNATFailure(t, errNoGateway, 25*time.Millisecond)

	listener, err := ListenWithFallbackContext(deadlineThatExpiresDuringDiscovery(t), 0)
	if err != nil {
		t.Fatalf("ListenWithFallbackContext() with expired deadline = %v, want the fallback listener", err)
	}
	if listener == nil {
		t.Fatal("expected a non-nil listener")
	}
	defer listener.Close()

	if !listener.IsFallback() {
		t.Error("expected IsFallback() to be true when NAT traversal failed")
	}

	// The returned listener must be a live, dialable socket, not a stub.
	conn, dialErr := net.Dial("tcp", listener.Addr().String())
	if dialErr != nil {
		t.Fatalf("fallback listener is not dialable: %v", dialErr)
	}
	_ = conn.Close()
}

func TestListenPacketWithFallbackContext_DeadlineExpiredStillFallsBack(t *testing.T) {
	installNATFailure(t, errNoGateway, 25*time.Millisecond)

	listener, err := ListenPacketWithFallbackContext(deadlineThatExpiresDuringDiscovery(t), 0)
	if err != nil {
		t.Fatalf("ListenPacketWithFallbackContext() with expired deadline = %v, want the fallback listener", err)
	}
	if listener == nil {
		t.Fatal("expected a non-nil listener")
	}
	defer listener.Close()

	if !listener.IsFallback() {
		t.Error("expected IsFallback() to be true when NAT traversal failed")
	}
}

func TestListenWithFallbackContext_ExplicitCancelIsHonoured(t *testing.T) {
	// Cancellation is a request to stop, not a budget: it must still fail, and
	// it must not bind a socket behind the caller's back.
	forceNATFailure(t, errNoGateway)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if l, err := ListenWithFallbackContext(ctx, 0); err == nil {
		_ = l.Close()
		t.Error("ListenWithFallbackContext() on an explicitly cancelled context should error")
	}
	if l, err := ListenPacketWithFallbackContext(ctx, 0); err == nil {
		_ = l.Close()
		t.Error("ListenPacketWithFallbackContext() on an explicitly cancelled context should error")
	}
}

func TestListenWithFallbackContext_NATSucceedsUnchanged(t *testing.T) {
	// The success path must not be touched by the fallback change.
	origTCP := listenWithNAT
	t.Cleanup(func() { listenWithNAT = origTCP })

	fake, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	// The fake is owned by the listener under test; Close() closes it.

	listenWithNAT = func(context.Context, int) (*NATListener, error) {
		return &NATListener{
			listener:     fake,
			externalPort: 8080,
			externalIP:   "203.0.113.9",
			addr:         NewNATAddr("tcp", fake.Addr().String(), "203.0.113.9:8080"),
		}, nil
	}

	listener, err := ListenWithFallbackContext(context.Background(), 0)
	if err != nil {
		t.Fatalf("ListenWithFallbackContext() = %v", err)
	}
	defer listener.Close()

	if listener.listener != fake {
		t.Error("the NAT-provided listener must be returned untouched")
	}
	if listener.IsFallback() {
		t.Error("IsFallback() must be false when NAT traversal succeeded")
	}
}
