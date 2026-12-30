package network

import (
	"encoding/csv"
	"fmt"
	"io"
	"slices"
)

// ReadEndpoints validates the entire CSV before returning any endpoints.
// Record numbers start at 1 for the header and count logical CSV records.
func ReadEndpoints(r io.Reader) ([]Endpoint, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = 3

	header, err := reader.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("empty CSV: missing header at record 1")
	}
	if err != nil {
		return nil, fmt.Errorf("record 1: reading CSV header: %w", err)
	}
	if !slices.Equal(header, []string{"host", "port", "description"}) {
		return nil, fmt.Errorf("record 1: expected header host,port,description")
	}

	var endpoints []Endpoint
	for record := 2; ; record++ {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("record %d: %w", record, err)
		}

		endpoint, err := NewEndpoint(fields[0], fields[1], fields[2])
		if err != nil {
			return nil, fmt.Errorf("record %d: %w", record, err)
		}
		endpoints = append(endpoints, endpoint)
	}
	if len(endpoints) == 0 {
		return nil, fmt.Errorf("no endpoints after the header at record 1")
	}
	return endpoints, nil
}
