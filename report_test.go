package main

import (
	"errors"
	"net/netip"
	"strings"
	"syscall"
	"testing"

	"github.com/sharma03r/clusterops/internal/network"
)

func TestReportExitCode(t *testing.T) {
	endpoint := network.Endpoint{Host: "api.test", Port: 443, Description: "two\nlines"}
	connected := network.AddressResult{
		IP:    netip.MustParseAddr("192.0.2.1"),
		TCP:   network.TCPConnected,
		Names: []string{"one.test.", "two.test."},
	}
	warning := network.AddressResult{
		IP:           netip.MustParseAddr("192.0.2.2"),
		TCP:          network.TCPConnected,
		ReverseError: errors.New("no PTR records"),
	}
	refused := network.AddressResult{
		IP:  netip.MustParseAddr("192.0.2.3"),
		TCP: network.TCPRefused,
		Err: syscall.ECONNREFUSED,
	}
	tests := []struct {
		name       string
		report     network.Report
		wantCode   int
		wantOutput []string
		wantErr    string
	}{
		{
			name: "PTR warning alone does not fail",
			report: network.Report{Passed: 1, Endpoints: []network.EndpointResult{{
				Endpoint: endpoint, Status: network.StatusPass, Addresses: []network.AddressResult{warning},
			}}},
			wantCode:   0,
			wantOutput: []string{"PASS", "CONNECTED", "192.0.2.2", "two\\nlines"},
			wantErr:    "warning: reverse DNS for 192.0.2.2: no PTR records",
		},
		{
			name: "degraded endpoint counts once",
			report: network.Report{Degraded: 1, Endpoints: []network.EndpointResult{{
				Endpoint: endpoint, Status: network.StatusDegraded, Addresses: []network.AddressResult{connected, refused},
			}}},
			wantCode: 1,
			wantOutput: []string{"192.0.2.1", "CONNECTED", "one.test., two.test.", "192.0.2.3", "REFUSED",
				"Total endpoints: 1  PASS: 0  DEGRADED: 1  FAIL: 0"},
			wantErr: "api.test (192.0.2.3:443)",
		},
		{
			name: "DNS failure",
			report: network.Report{Failed: 1, Endpoints: []network.EndpointResult{{
				Endpoint: endpoint, Status: network.StatusFail, DNSError: errors.New("no addresses"),
			}}},
			wantCode:   1,
			wantOutput: []string{"api.test", "443", "DNS_FAILURE", "FAIL: 1"},
			wantErr:    "DNS resolution failed: no addresses",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := reportExitCode(&stdout, &stderr, tc.report)
			if code != tc.wantCode || !strings.Contains(stderr.String(), tc.wantErr) {
				t.Errorf("exit = %d, stderr = %q, want %d and %q", code, stderr.String(), tc.wantCode, tc.wantErr)
			}
			for _, want := range tc.wantOutput {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("report missing %q: %s", want, stdout.String())
				}
			}
		})
	}
}
