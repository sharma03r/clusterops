package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/sharma03r/clusterops/internal/network"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: clusterops <csv-file>")
		return 2
	}

	path := args[0]
	file, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	endpoints, err := network.ReadEndpoints(file)
	closeErr := file.Close()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", path, err)
		return 1
	}
	if closeErr != nil {
		fmt.Fprintln(stderr, closeErr)
		return 1
	}

	if err := printEndpoints(stdout, endpoints); err != nil {
		fmt.Fprintf(stderr, "writing endpoints: %v\n", err)
		return 1
	}
	return 0
}

func printEndpoints(out io.Writer, endpoints []network.Endpoint) error {
	// Keep quoted CSV fields containing tabs or line breaks in a single cell.
	cell := strings.NewReplacer("\t", "\\t", "\n", "\\n", "\r", "\\r", "\v", "\\v", "\f", "\\f")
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
