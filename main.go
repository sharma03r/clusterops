package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/sharma03r/clusterops/internal/network"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("clusterops", flag.ContinueOnError)
	flags.SetOutput(stderr)
	timeout := flags.Duration("timeout", network.DefaultTimeout, "timeout for each DNS lookup or TCP connection")
	reverse := flags.Bool("reverse-dns", false, "look up PTR records and warn on failure")
	list := flags.Bool("list", false, "validate and list the CSV without network access")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: clusterops <csv-file>")
		fmt.Fprintln(stderr, "       clusterops [options] <csv-file>")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		flags.Usage()
		return 2
	}
	if *timeout <= 0 {
		fmt.Fprintln(stderr, "--timeout must be positive")
		return 2
	}
	if *list && *reverse {
		fmt.Fprintln(stderr, "--list cannot be combined with --reverse-dns")
		return 2
	}

	path := flags.Arg(0)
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
	if *list {
		if err := printEndpoints(stdout, endpoints); err != nil {
			fmt.Fprintf(stderr, "writing endpoints: %v\n", err)
			return 1
		}
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	checker := network.Checker{Timeout: *timeout, ReverseDNS: *reverse}
	report, err := checker.Check(ctx, endpoints)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return reportExitCode(stdout, stderr, report)
}

func reportExitCode(stdout, stderr io.Writer, report network.Report) int {
	if err := printReport(stdout, stderr, report); err != nil {
		fmt.Fprintf(stderr, "writing report: %v\n", err)
		return 1
	}
	if report.Degraded > 0 || report.Failed > 0 {
		return 1
	}
	return 0
}
