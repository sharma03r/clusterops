# ClusterOps

ClusterOps checks IPv4 TCP reachability for endpoints in a CSV file. **Running it with a CSV path starts network checks.** Use only destinations and ports you have permission to check.

## Build and run

Build with Go 1.25.1 or newer. The project uses only the standard library.

```sh
go build -o clusterops .
./clusterops --list configs/endpoint.csv
```

The `--list` flag validates the file and displays the original endpoint table offline. The CSV must start with `host,port,description` and contain at least one data record. Each record needs all three fields, even when the description is empty. ClusterOps validates the entire file before contacting any endpoint.

For a file containing your authorized endpoints, put options before the path.

```sh
./clusterops endpoints.csv
./clusterops --timeout 2s --reverse-dns endpoints.csv
```

- The checker processes endpoints in CSV order. Literal IPv4 addresses skip forward DNS. For each hostname, it tries every distinct IPv4 answer in resolver order on the configured port.
- Each lookup and each TCP attempt gets a fresh timeout of `5s` by default. Use a positive Go duration such as `500ms` or `10s`. The total runtime can exceed this limit.
- A successful TCP handshake is sufficient. ClusterOps closes the socket immediately and sends no application data. It does not test TLS or application health.
- `--reverse-dns` looks up PTR names for each address. Missing records and lookup errors produce warnings. PTR names may differ from the configured hostname.
- Ctrl+C cancels the run. Individual DNS and connection failures allow the remaining endpoints to run.

## Reading the report

The table goes to standard output. Each row shows the endpoint status and one address result. A failed forward lookup produces a single `DNS_FAILURE` row. Diagnostics and warnings go to standard error.

| Status | Meaning |
| --- | --- |
| PASS | Every IPv4 address connected |
| DEGRADED | Some addresses connected and others failed |
| FAIL | No addresses connected or IPv4 resolution failed |

The summary counts each CSV endpoint once. The process exits with `0` for success, `1` for degraded connectivity, failure or cancellation, and `2` for invalid command usage. Use the compiled executable when a script needs these exit codes.

## Tests

`go test -cover ./...` uses loopback TCP listeners, mocked DNS answers and a fake clock. The tests need permission to bind temporary ports on `127.0.0.1` and require no external network access.
