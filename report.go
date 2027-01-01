package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/sharma03r/clusterops/internal/network"
)

// Keep tabs and line breaks in CSV fields or DNS responses inside one cell.
func cellReplacer() *strings.Replacer {
	return strings.NewReplacer("\t", "\\t", "\n", "\\n", "\r", "\\r", "\v", "\\v", "\f", "\\f")
}

func printEndpoints(out io.Writer, endpoints []network.Endpoint) error {
	cell := cellReplacer()
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "HOST\tPORT\tDESCRIPTION")
	for _, endpoint := range endpoints {
		fmt.Fprintf(table, "%s\t%d\t%s\n",
			cell.Replace(endpoint.Host), endpoint.Port, cell.Replace(endpoint.Description))
	}
	if err := table.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "\nTotal endpoints: %d\n", len(endpoints))
	return err
}

func printReport(out, stderr io.Writer, report network.Report) error {
	cell := cellReplacer()
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "HOST\tPORT\tSTATUS\tIPV4\tRESULT\tPTR\tDESCRIPTION")
	for _, result := range report.Endpoints {
		host := cell.Replace(result.Endpoint.Host)
		port := result.Endpoint.Port
		description := cell.Replace(result.Endpoint.Description)
		if result.DNSError != nil {
			fmt.Fprintf(table, "%s\t%d\t%s\t-\tDNS_FAILURE\t-\t%s\n", host, port, result.Status, description)
			fmt.Fprintf(stderr, "%s (port %d): DNS resolution failed: %v\n", host, port, result.DNSError)
			continue
		}

		for _, address := range result.Addresses {
			ptr := "-"
			if len(address.Names) > 0 {
				ptr = cell.Replace(strings.Join(address.Names, ", "))
			}
			fmt.Fprintf(table, "%s\t%d\t%s\t%s\t%s\t%s\t%s\n",
				host, port, result.Status, address.IP, address.TCP, ptr, description)
			if address.Err != nil {
				fmt.Fprintf(stderr, "%s (%s:%d): %v\n", host, address.IP, port, address.Err)
			}
			if address.ReverseError != nil {
				fmt.Fprintf(stderr, "warning: reverse DNS for %s: %v\n", address.IP, address.ReverseError)
			}
		}
	}
	if err := table.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "\nTotal endpoints: %d  PASS: %d  DEGRADED: %d  FAIL: %d\n",
		len(report.Endpoints), report.Passed, report.Degraded, report.Failed)
	return err
}
