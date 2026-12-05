// Package netguard builds HTTP clients that refuse private network addresses,
// to prevent SSRF when the gateway fetches descriptors and calls services.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

var ErrPrivateAddress = errors.New("private network address blocked")

// IsBlocked reports whether an IP must be refused when private networks are not allowed.
func IsBlocked(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
		ip.IsInterfaceLocalMulticast() ||
		// 100.64.0.0/10 (CGNAT) and the cloud metadata endpoint are excluded too.
		netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// Dialer returns a dialer that validates the resolved IP at connection time.
func Dialer(allowPrivate bool) *net.Dialer {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	if allowPrivate {
		return d
	}
	d.Control = func(network, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return err
		}
		if IsBlocked(ip) {
			return fmt.Errorf("%w: %s", ErrPrivateAddress, ip)
		}
		return nil
	}
	return d
}

// Transport returns an http.Transport using the guarded dialer.
func Transport(allowPrivate bool) *http.Transport {
	d := Dialer(allowPrivate)
	return &http.Transport{
		Proxy:                 nil, // traffic to services never goes through an environment proxy
		DialContext:           func(ctx context.Context, n, a string) (net.Conn, error) { return d.DialContext(ctx, n, a) },
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
}

// Client returns a guarded http.Client with an overall timeout.
func Client(allowPrivate bool, timeout time.Duration) *http.Client {
	return &http.Client{Transport: Transport(allowPrivate), Timeout: timeout}
}
