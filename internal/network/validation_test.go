package network

import "testing"

func TestValidateIPv4(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"private address", "192.168.1.10", false},
		{"another private range", "10.0.0.1", false},
		{"unspecified address", "0.0.0.0", false},
		{"octet too large", "256.10.10.10", true},
		{"missing octet", "192.168.1", true},
		{"leading zero", "192.168.01.1", true},
		{"hostname", "google.com", true},
		{"IPv6 loopback", "::1", true},
		{"empty", "", true},
		{"IPv4-mapped IPv6", "::ffff:192.0.2.1", true},
		{"trailing space", "192.0.2.1 ", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateIPv4(tc.input)
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidateIPv4(%q) error = %v, wantErr = %t", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestParsePort(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    uint16
		wantErr bool
	}{
		{"HTTPS", "443", 443, false},
		{"Kubernetes API", "6443", 6443, false},
		{"minimum", "1", 1, false},
		{"maximum", "65535", 65535, false},
		{"above maximum", "65536", 0, true},
		{"zero", "0", 0, true},
		{"negative", "-1", 0, true},
		{"letters", "abc", 0, true},
		{"empty", "", 0, true},
		{"leading space", " 443", 0, true},
		{"integer overflow", "18446744073709551616", 0, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParsePort(tc.input)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Errorf("ParsePort(%q) = (%d, %v), want port %d, wantErr = %t",
					tc.input, got, err, tc.want, tc.wantErr)
			}
		})
	}
}
