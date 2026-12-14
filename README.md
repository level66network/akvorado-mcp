# akvorado-mcp

A read-only [MCP](https://modelcontextprotocol.io) server for
[Akvorado](https://github.com/akvorado/akvorado): ask an assistant about your
flow data. It uses the HTTP API of the Akvorado console, not ClickHouse. Tested
with Akvorado 2026.10.1; that API can change between releases.

## Quick start

Local client over stdio:

```json
{
  "mcpServers": {
    "akvorado": {
      "command": "docker",
      "args": ["run", "--rm", "-i", "-e", "AKVORADO_URL", "ghcr.io/level66network/akvorado-mcp"],
      "env": { "AKVORADO_URL": "http://akvorado.example.net:8080" }
    }
  }
}
```

Streamable HTTP on `/mcp`, health check on `/healthz`:

```sh
export MCP_AUTH_TOKEN=$(openssl rand -hex 32)
docker run --rm -p 127.0.0.1:8080:8080 \
  -e AKVORADO_URL=http://akvorado-console:8080 \
  -e MCP_LISTEN=:8080 -e MCP_AUTH_TOKEN \
  ghcr.io/level66network/akvorado-mcp
```

Or build the binary with `make build`.

Images are tagged `latest` and, for releases, `vYY.MM.XX` (year, month,
number).

Each release also has binaries for Linux (amd64, arm64) and macOS (arm64) on its
[releases page](https://github.com/level66network/akvorado-mcp/releases), with
`SHA256SUMS` and a build attestation. Check one with:

```sh
sha256sum --check --ignore-missing SHA256SUMS
gh attestation verify akvorado-mcp_vYY.MM.XX_linux_amd64.tar.gz --repo level66network/akvorado-mcp
```

## Tools

| Tool | Purpose |
|---|---|
| `describe_schema` | Time, dimensions, exporters, limits and your network notes |
| `top_traffic` | Rank traffic by dimensions |
| `traffic_over_time` | Time series with average, min, max, 95th percentile and peak |
| `compare_traffic` | Largest increases and drops between two time ranges |
| `explain_spike` | Find a spike and what is behind it |
| `traffic_chart` | Graph as PNG |
| `traffic_sankey` | Sankey diagram of traffic paths as PNG |
| `traffic_report` | Totals and top lists |
| `filter_help`, `validate_filter`, `complete_filter` | Write filters |

Rankings average over the whole range, so sporadic traffic shows lower rates
than in the console.

## Configuration

| Variable | Flag | Meaning |
|---|---|---|
| `AKVORADO_URL` | `-url` | Console URL, including any path prefix. Required. |
| `AKVORADO_HEADERS` | | Extra request headers, one `Name: value` per line |
| `AKVORADO_CONTEXT_FILE` | `-context-file` | Notes about your network, at most 16 KiB |
| `AKVORADO_HIDE_DIMENSIONS` | `-hide-dimensions` | Dimensions that cannot be queried, comma-separated |
| `AKVORADO_MAX_RANGE` | `-max-range` | Longest range per query, like `12h` or `30d` |
| `AKVORADO_DISABLE_CHARTS` | `-disable-charts` | Leave out `traffic_chart` and `traffic_sankey`, for clients without image support |
| `MCP_LISTEN` | `-listen` | Serve HTTP on this address instead of stdio |
| `MCP_AUTH_TOKEN` | | Bearer token for HTTP clients, at least 16 characters |
| | `-allow-unauthenticated` | Allow a non-loopback listener without a token |

Network notes help the assistant, for example:

```text
Our ASN is 64500.
"Inbound" means InIfBoundary = external.
```

## Security

- Anyone who can call this server can query all flow data its Akvorado user can
  see, including IP addresses.
- Results and network notes go to your MCP client's model provider.
- The Akvorado console trusts headers from its proxy. Connect to it directly, on
  a trusted network.
- The server speaks plain HTTP. Put TLS in front of it outside a trusted network.
- Without a token, anyone who can reach the listener can use it, including web
  pages through DNS rebinding unless it listens on loopback only.
- `AKVORADO_HIDE_DIMENSIONS` matches names only. Hiding `SrcAddr` still leaves
  `SrcNetPrefix` and `SrcAddrNAT`, and `DstASPath` contains `DstAS`. List every
  column that carries the data, or do not collect it.

## License

[MIT](LICENSE). Dependencies: [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
Contributions: [CONTRIBUTING.md](CONTRIBUTING.md).
