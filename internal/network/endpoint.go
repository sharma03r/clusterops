package network

import (
	"fmt"
	"strings"
)

// Endpoint represents a network destination and its description.
type Endpoint struct {
	Host        string
	Port        uint16
	Description string
}

func (e *Endpoint) validateHost() error {
	if e.Host == "" {
		return fmt.Errorf("host cannot be empty")
	}
	return nil
}

func NewEndpoint(host, port, description string) (Endpoint, error) {
	host = strings.TrimSpace(host)
	port = strings.TrimSpace(port)
	description = strings.TrimSpace(description)
	endpoint := Endpoint{
		Host:        host,
		Description: description,
	}
	if err := endpoint.validateHost(); err != nil {
		return Endpoint{}, fmt.Errorf("invalid hostname: %w", err)
	}
	parsedPort, err := ParsePort(port)

	if err != nil {
		return Endpoint{}, fmt.Errorf("endpoint %q: %w", host, err)
	}

	endpoint.Port = parsedPort
	return endpoint, nil
}
