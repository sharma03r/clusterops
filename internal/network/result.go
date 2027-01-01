package network

import "net/netip"

type EndpointStatus string

const (
	StatusPass     EndpointStatus = "PASS"
	StatusDegraded EndpointStatus = "DEGRADED"
	StatusFail     EndpointStatus = "FAIL"
)

type TCPStatus string

const (
	TCPConnected   TCPStatus = "CONNECTED"
	TCPTimeout     TCPStatus = "TIMEOUT"
	TCPRefused     TCPStatus = "REFUSED"
	TCPUnreachable TCPStatus = "UNREACHABLE"
	TCPError       TCPStatus = "ERROR"
)

// AddressResult describes one TCP handshake and the optional PTR lookup.
// ReverseError is a warning and never affects the TCP or endpoint status.
type AddressResult struct {
	IP           netip.Addr
	TCP          TCPStatus
	Err          error
	Names        []string
	ReverseError error
}

type EndpointResult struct {
	Endpoint  Endpoint
	Status    EndpointStatus
	DNSError  error
	Addresses []AddressResult
}

// Report counts endpoints, not the number of resolved addresses.
type Report struct {
	Endpoints []EndpointResult
	Passed    int
	Degraded  int
	Failed    int
}
