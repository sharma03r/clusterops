package network

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

const csvHeader = "host,port,description\n"

func TestReadEndpoints(t *testing.T) {
	tests := []struct {
		name string
		csv  string
		want []Endpoint
	}{
		{
			name: "multiple records and quoted comma",
			csv:  csvHeader + "api.example.com,6443,API\n192.168.1.10,443,\"Registry, production\"\n",
			want: []Endpoint{
				{Host: "api.example.com", Port: 6443, Description: "API"},
				{Host: "192.168.1.10", Port: 443, Description: "Registry, production"},
			},
		},
		{
			name: "trim whitespace and allow empty description without final newline",
			csv:  csvHeader + " api , 1 ,",
			want: []Endpoint{{Host: "api", Port: 1}},
		},
		{
			name: "CRLF and quoted multiline description",
			csv:  "host,port,description\r\ndb,65535,\"primary\r\n\"\"east\"\"\"\r\n",
			want: []Endpoint{{Host: "db", Port: 65535, Description: "primary\n\"east\""}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadEndpoints(strings.NewReader(tc.csv))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestReadEndpointsInvalid(t *testing.T) {
	const valid = csvHeader + "api,443,API\n"
	tests := []struct {
		name    string
		csv     string
		wantErr string
	}{
		{"empty file", "", "empty CSV"},
		{"blank lines only", "\n\r\n", "empty CSV"},
		{"header only", csvHeader, "no endpoints"},
		{"blank lines after header", csvHeader + "\n\n", "no endpoints"},
		{"reordered header", "port,host,description\n443,api,API", "record 1"},
		{"header case", "Host,port,description\napi,443,API", "record 1"},
		{"header whitespace", "host, port,description\napi,443,API", "record 1"},
		{"short header", "host,port\napi,443", "record 1"},
		{"extra header field", "host,port,description,other\napi,443,API,x", "record 1"},
		{"malformed header", "\"host,port,description", "record 1"},
		{"missing description field", valid + "db,5432", "record 3"},
		{"extra field", valid + "db,5432,DB,extra", "record 3"},
		{"unterminated quote", valid + "db,5432,\"DB", "record 3"},
		{"empty host", csvHeader + "  ,443,API", "record 2: invalid hostname"},
		{"empty port", csvHeader + "api,,API", "record 2: "},
		{"invalid port after valid record", valid + "db,65536,DB", "record 3: "},
		{"logical record after multiline field", csvHeader + "api,443,\"one\ntwo\"\ndb,0,DB", "record 3: "},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadEndpoints(strings.NewReader(tc.csv))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("got error %v, want error containing %q", err, tc.wantErr)
			}
			if got != nil {
				t.Errorf("got partial results %#v, want nil", got)
			}
		})
	}
}

func TestReadEndpointsReadError(t *testing.T) {
	r := io.MultiReader(strings.NewReader(csvHeader+"api,443,API\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
	got, err := ReadEndpoints(r)
	if got != nil || !errors.Is(err, io.ErrUnexpectedEOF) || !strings.Contains(err.Error(), "record 3") {
		t.Errorf("got (%v, %v), want nil and wrapped read error at record 3", got, err)
	}
}
