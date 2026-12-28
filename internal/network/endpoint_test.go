package network

import "testing"

func TestNewEndpoint(t *testing.T) {
	tests := []struct {
		name        string
		host        string
		port        string
		description string
		want        Endpoint
		wantErr     bool
	}{
		{"valid hostname", "api.example.com", "6443", "API", Endpoint{Host: "api.example.com", Port: 6443, Description: "API"}, false},
		{"valid IPv4", "192.168.1.10", "443", "Registry", Endpoint{Host: "192.168.1.10", Port: 443, Description: "Registry"}, false},
		{"empty host", "", "443", "Registry", Endpoint{}, true},
		{"whitespace host", "   ", "443", "Registry", Endpoint{}, true},
		{"port above maximum", "api.example.com", "65536", "API", Endpoint{}, true},
		{"non-numeric port", "api.example.com", "abc", "API", Endpoint{}, true},
		{"empty description", "api.example.com", "443", "", Endpoint{Host: "api.example.com", Port: 443, Description: ""}, false},
		{"trim whitespace", " api.example.com ", " 443 ", " API ", Endpoint{Host: "api.example.com", Port: 443, Description: "API"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewEndpoint(tc.host, tc.port, tc.description)
			if (err != nil) != tc.wantErr {
				t.Errorf("NewEndpoint() error = %v, wantErr = %t",
					err, tc.wantErr)
			}

			if got != tc.want {
				t.Errorf("NewEndpoint() got %#v, want %#v",
					got, tc.want)
			}
		})
	}
}
