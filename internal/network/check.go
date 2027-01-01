package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"
	"time"
)

// DefaultTimeout applies separately to each DNS lookup and TCP connection.
const DefaultTimeout = 5 * time.Second

// Checker runs one operation at a time. Its zero value uses the system
// resolver, a TCP dialer and DefaultTimeout for each operation.
type Checker struct {
	Timeout    time.Duration
	ReverseDNS bool

	resolver resolver
	dial     func(context.Context, string, string) (net.Conn, error)
}

// Both net.Resolver and the test resolver implement this interface.
type resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// Check records individual DNS and TCP failures in the report. Only a
// canceled parent context or an invalid timeout stops the entire run.
func (c Checker) Check(ctx context.Context, endpoints []Endpoint) (Report, error) {
	if c.Timeout < 0 {
		return Report{}, errors.New("timeout cannot be negative")
	}
	if c.Timeout == 0 {
		c.Timeout = DefaultTimeout
	}
	if c.resolver == nil {
		c.resolver = &net.Resolver{}
	}
	if c.dial == nil {
		c.dial = (&net.Dialer{}).DialContext
	}

	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	var report Report
	for _, endpoint := range endpoints {
		result := c.checkEndpoint(ctx, endpoint)
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		report.Endpoints = append(report.Endpoints, result)
		switch result.Status {
		case StatusPass:
			report.Passed++
		case StatusDegraded:
			report.Degraded++
		case StatusFail:
			report.Failed++
		}
	}
	return report, nil
}

func (c Checker) checkEndpoint(ctx context.Context, endpoint Endpoint) EndpointResult {
	result := EndpointResult{Endpoint: endpoint, Status: StatusFail}
	ips, err := c.resolve(ctx, endpoint.Host)
	if err != nil {
		result.DNSError = err
		return result
	}

	connected := 0
	for _, ip := range ips {
		if ctx.Err() != nil {
			return result
		}
		address := AddressResult{IP: ip}
		address.Err = c.connect(ctx, ip, endpoint.Port)
		address.TCP = classifyTCP(address.Err)
		if address.TCP == TCPConnected {
			connected++
		}
		if c.ReverseDNS && ctx.Err() == nil {
			address.Names, address.ReverseError = c.reverse(ctx, ip)
		}
		result.Addresses = append(result.Addresses, address)
	}

	switch {
	case connected == len(ips):
		result.Status = StatusPass
	case connected > 0:
		result.Status = StatusDegraded
	}
	return result
}

func (c Checker) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Is4() {
			return nil, fmt.Errorf("%q is not an IPv4 address", host)
		}
		return []netip.Addr{ip}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	answers, err := c.resolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}

	// Normalize IPv4-mapped answers and keep each address once, in DNS order.
	var ips []netip.Addr
	seen := make(map[netip.Addr]bool)
	for _, answer := range answers {
		ip := answer.Unmap()
		if ip.Is4() && !seen[ip] {
			ips = append(ips, ip)
			seen[ip] = true
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no IPv4 addresses for %q", host)
	}
	return ips, nil
}

func (c Checker) connect(ctx context.Context, ip netip.Addr, port uint16) error {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	target := netip.AddrPortFrom(ip, port)
	conn, err := c.dial(ctx, "tcp4", target.String())
	if err != nil {
		return err
	}
	// A successful handshake establishes reachability. Send no application data.
	_ = conn.Close()
	return nil
}

func (c Checker) reverse(ctx context.Context, ip netip.Addr) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	names, err := c.resolver.LookupAddr(ctx, ip.String())
	if err == nil && len(names) == 0 {
		return nil, errors.New("no PTR records")
	}
	return names, err
}

func classifyTCP(err error) TCPStatus {
	var netErr net.Error
	switch {
	case err == nil:
		return TCPConnected
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, syscall.ETIMEDOUT),
		errors.As(err, &netErr) && netErr.Timeout():
		return TCPTimeout
	case errors.Is(err, syscall.ECONNREFUSED):
		return TCPRefused
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return TCPUnreachable
	default:
		return TCPError
	}
}
