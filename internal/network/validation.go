package network

import (
	"fmt"
	"net/netip"
	"strconv"
)

// ValidateIPv4 accepts only dotted-decimal IPv4 addresses.
func ValidateIPv4(ip string) error {
	addr, err := netip.ParseAddr(ip)
	if err != nil || !addr.Is4() {
		return fmt.Errorf("invalid IPv4 address: %q", ip)
	}
	return nil
}

// ParsePort parses a decimal port number in the range 1–65535.
func ParsePort(port string) (uint16, error) {

	portNumber, err := strconv.ParseUint(port, 10, 16)

	if err != nil {
		return 0, fmt.Errorf("invalid port: %w", err)
	}
	if portNumber == 0 {
		return 0, fmt.Errorf("invalid port: %q", port)
	}
	return uint16(portNumber), nil
}
