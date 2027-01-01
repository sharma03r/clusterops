package network

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// Unconfigured functions intentionally fail the test if called.
type fakeResolver struct {
	forward func(context.Context, string, string) ([]netip.Addr, error)
	reverse func(context.Context, string) ([]string, error)
}

func (r fakeResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return r.forward(ctx, network, host)
}

func (r fakeResolver) LookupAddr(ctx context.Context, ip string) ([]string, error) {
	return r.reverse(ctx, ip)
}

func TestLiteralIPv4ConnectsAndCloses(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	endpoint := Endpoint{Host: "127.0.0.1", Port: port}
	checker := Checker{resolver: fakeResolver{}} // No DNS calls allowed.
	report, err := checker.Check(t.Context(), []Endpoint{endpoint})
	if err != nil {
		t.Fatal(err)
	}
	if report.Passed != 1 || report.Endpoints[0].Addresses[0].TCP != TCPConnected {
		t.Fatalf("unexpected report: %+v", report)
	}

	// The kernel queues the connection until Accept. No server goroutine is needed.
	if err := listener.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Fatalf("expected immediate close without data, got (%d, %v)", n, err)
	}
}

func TestClassifyTCP(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want TCPStatus
	}{
		{"success", nil, TCPConnected},
		{"deadline", context.DeadlineExceeded, TCPTimeout},
		{"network timeout", &net.DNSError{IsTimeout: true}, TCPTimeout},
		{"system timeout", syscall.ETIMEDOUT, TCPTimeout},
		{"refused", syscall.ECONNREFUSED, TCPRefused},
		{"network unreachable", syscall.ENETUNREACH, TCPUnreachable},
		{"host unreachable", syscall.EHOSTUNREACH, TCPUnreachable},
		{"other error", errors.New("connection refused"), TCPError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.err
			if err != nil {
				err = &net.OpError{Op: "dial", Net: "tcp4", Err: os.NewSyscallError("connect", err)}
			}
			if got := classifyTCP(err); got != tc.want {
				t.Errorf("classifyTCP(%v) = %s, want %s", err, got, tc.want)
			}
		})
	}
}

func TestCheckMultipleEndpoints(t *testing.T) {
	dnsErr := &net.DNSError{Name: "missing.test", IsNotFound: true}
	endpoints := []Endpoint{
		{Host: "missing.test", Port: 80},
		{Host: "api.test", Port: 6443},
		{Host: "192.0.2.3", Port: 443},
		{Host: "192.0.2.4", Port: 5432},
	}

	var calls []string
	checker := Checker{
		resolver: fakeResolver{forward: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
			calls = append(calls, network+" "+host)
			if host == "missing.test" {
				return nil, dnsErr
			}
			return []netip.Addr{
				netip.MustParseAddr("192.0.2.1"),
				netip.MustParseAddr("::1"),
				netip.MustParseAddr("::ffff:192.0.2.1"),
				netip.MustParseAddr("::ffff:192.0.2.2"),
			}, nil
		}},
		dial: func(ctx context.Context, network, target string) (net.Conn, error) {
			calls = append(calls, network+" "+target)
			switch target {
			case "192.0.2.1:6443":
				return nil, context.DeadlineExceeded
			case "192.0.2.3:443":
				return nil, syscall.ECONNREFUSED
			default:
				client, server := net.Pipe()
				t.Cleanup(func() { server.Close() })
				return client, nil
			}
		},
	}
	report, err := checker.Check(t.Context(), endpoints)
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{"ip4 missing.test", "ip4 api.test", "tcp4 192.0.2.1:6443",
		"tcp4 192.0.2.2:6443", "tcp4 192.0.2.3:443", "tcp4 192.0.2.4:5432"}
	if !slices.Equal(calls, wantCalls) {
		t.Fatalf("operations = %v, want %v", calls, wantCalls)
	}
	if len(report.Endpoints) != 4 || report.Passed != 1 || report.Degraded != 1 || report.Failed != 2 {
		t.Fatalf("unexpected counts: %+v", report)
	}
	for i, want := range []EndpointStatus{StatusFail, StatusDegraded, StatusFail, StatusPass} {
		if result := report.Endpoints[i]; result.Status != want || result.Endpoint != endpoints[i] {
			t.Errorf("endpoint %d = %+v, want %v %s", i, result, endpoints[i], want)
		}
	}
	if !errors.Is(report.Endpoints[0].DNSError, dnsErr) || len(report.Endpoints[0].Addresses) != 0 {
		t.Errorf("unexpected DNS failure: %+v", report.Endpoints[0])
	}
	addresses := report.Endpoints[1].Addresses
	if len(addresses) != 2 || addresses[0].TCP != TCPTimeout || addresses[1].TCP != TCPConnected {
		t.Errorf("unexpected partial connectivity: %+v", addresses)
	}
}

func TestIndependentTimeouts(t *testing.T) {
	// Fake time lets the contexts really expire without slowing down the test.
	synctest.Test(t, func(t *testing.T) {
		const timeout = 250 * time.Millisecond
		checker := Checker{
			Timeout:    timeout,
			ReverseDNS: true,
			resolver: fakeResolver{
				forward: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
					<-ctx.Done()
					return nil, ctx.Err()
				},
				reverse: func(ctx context.Context, ip string) ([]string, error) {
					<-ctx.Done()
					return nil, ctx.Err()
				},
			},
			dial: func(ctx context.Context, network, target string) (net.Conn, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
		}
		start := time.Now()
		report, err := checker.Check(t.Context(), []Endpoint{
			{Host: "slow.test", Port: 443},
			{Host: "192.0.2.1", Port: 80},
		})
		if err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed != 3*timeout {
			t.Fatalf("three sequential timeouts took %s, want %s", elapsed, 3*timeout)
		}
		if report.Failed != 2 || !errors.Is(report.Endpoints[0].DNSError, context.DeadlineExceeded) {
			t.Fatalf("unexpected DNS timeout: %+v", report)
		}
		addr := report.Endpoints[1].Addresses[0]
		if addr.TCP != TCPTimeout || !errors.Is(addr.ReverseError, context.DeadlineExceeded) {
			t.Fatalf("unexpected address result: %+v", addr)
		}
	})
}

func TestReverseDNSIsAdvisory(t *testing.T) {
	ips := []netip.Addr{netip.MustParseAddr("192.0.2.5"), netip.MustParseAddr("192.0.2.6")}
	ptrErr := &net.DNSError{IsNotFound: true}
	tests := []struct {
		name        string
		names       []string
		err         error
		wantWarning bool
	}{
		{"multiple records", []string{"east.test.", "alias.test."}, nil, false},
		{"lookup failed", nil, ptrErr, true},
		{"empty answer", nil, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var lookups []string
			checker := Checker{
				ReverseDNS: true,
				resolver: fakeResolver{
					forward: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
						return ips, nil
					},
					reverse: func(ctx context.Context, ip string) ([]string, error) {
						lookups = append(lookups, ip)
						return tc.names, tc.err
					},
				},
				dial: func(ctx context.Context, network, target string) (net.Conn, error) {
					client, server := net.Pipe()
					t.Cleanup(func() { server.Close() })
					return client, nil
				},
			}
			report, err := checker.Check(t.Context(), []Endpoint{{Host: "api.test", Port: 443}})
			if err != nil || report.Passed != 1 || !slices.Equal(lookups, []string{"192.0.2.5", "192.0.2.6"}) {
				t.Fatalf("report = %+v, err = %v, PTR lookups = %v", report, err, lookups)
			}
			for _, addr := range report.Endpoints[0].Addresses {
				if !slices.Equal(addr.Names, tc.names) || (addr.ReverseError != nil) != tc.wantWarning {
					t.Errorf("unexpected PTR result: %+v", addr)
				}
			}
		})
	}
}

func TestNoIPv4Addresses(t *testing.T) {
	checker := Checker{
		resolver: fakeResolver{forward: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
			if host == "v6.test" {
				return []netip.Addr{netip.IPv6Loopback()}, nil
			}
			return nil, nil
		}},
		dial: func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("unexpected connection attempt")
			return nil, nil
		},
	}
	report, err := checker.Check(t.Context(), []Endpoint{
		{Host: "empty.test", Port: 80}, {Host: "v6.test", Port: 80}, {Host: "::1", Port: 80},
	})
	if err != nil || report.Failed != 3 {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
	for _, result := range report.Endpoints {
		if result.DNSError == nil || len(result.Addresses) != 0 {
			t.Errorf("unexpected result: %+v", result)
		}
	}
}

func TestParentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts := 0
	checker := Checker{
		ReverseDNS: true,
		resolver: fakeResolver{forward: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")}, nil
		}},
		dial: func(op context.Context, network, target string) (net.Conn, error) {
			attempts++
			cancel()
			return nil, op.Err()
		},
	}
	endpoints := []Endpoint{{Host: "api.test", Port: 80}, {Host: "127.0.0.1", Port: 81}}
	_, err := checker.Check(ctx, endpoints)
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatalf("got %v after %d attempts, want cancellation after one attempt", err, attempts)
	}
	// A context canceled before the run must stop even the first lookup.
	checker.resolver = fakeResolver{}
	if _, err := checker.Check(ctx, endpoints); !errors.Is(err, context.Canceled) {
		t.Fatalf("already canceled context: got %v", err)
	}
}

func TestCheckerTimeoutOptions(t *testing.T) {
	if _, err := (Checker{Timeout: -time.Second}).Check(t.Context(), nil); err == nil {
		t.Fatal("expected negative timeout to fail")
	}
	synctest.Test(t, func(t *testing.T) {
		checker := Checker{dial: func(ctx context.Context, network, target string) (net.Conn, error) {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) != 5*time.Second {
				t.Fatal("expected a five-second default timeout")
			}
			return nil, syscall.ECONNREFUSED
		}}
		if _, err := checker.Check(t.Context(), []Endpoint{{Host: "127.0.0.1", Port: 80}}); err != nil {
			t.Fatal(err)
		}
	})
}
