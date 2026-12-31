# pihole-exporter

![Build](https://github.com/szpaczyna/pihole-exporter/actions/workflows/continuous-integration.yml/badge.svg)
![License](https://img.shields.io/github/license/szpaczyna/pihole-exporter)
![Go version](https://img.shields.io/github/go-mod/go-version/szpaczyna/pihole-exporter)
[![Buy Me a Coffee](https://img.shields.io/badge/Buy%20Me%20a%20Coffee-shpaq-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/shpaq)

A Prometheus exporter for the [Pi-hole](https://pi-hole.net/) v6 REST API, written in Go and tested against FTL v6.8. It keeps the metric names, labels and help strings of [nbx3/pihole-exporter](https://github.com/nbx3/pihole-exporter) and adds metrics for query status, DNS cache, DHCP messages, system load and update checks.

The exporter logs in with an app password (or the web password), or runs without a session when the Pi-hole has no password set. It holds one API session per process, renews it before it expires and deletes it on shutdown. Each scrape sends 20 GET requests one after another over a single connection, because FTL has crashed on concurrent API requests in the past. The exporter reuses a successful scrape for `CACHE_TTL` seconds.

The exporter serves only Pi-hole metrics. For host metrics such as disk and network interfaces, run [node_exporter](https://github.com/prometheus/node_exporter) next to it.

## Metrics

All metrics are gauges, including the ones ending in `_total`, to keep the nbx3 names. When the Pi-hole API omits a field, the exporter omits the series instead of reporting 0. The "Since" column marks metrics that nbx3/pihole-exporter also exports (`nbx3`) and metrics added by this exporter (`new`).

### DNS queries (`/api/stats/summary`, `/api/dns/blocking`)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_dns_queries_total` | - | Total DNS queries | nbx3 |
| `pihole_ads_blocked_total` | - | Total ads blocked | nbx3 |
| `pihole_ads_percentage` | - | Percentage of queries blocked | nbx3 |
| `pihole_unique_domains` | - | Unique domains queried | nbx3 |
| `pihole_queries_forwarded` | - | Queries forwarded to upstream | nbx3 |
| `pihole_queries_cached` | - | Queries answered from cache | nbx3 |
| `pihole_query_frequency` | - | DNS queries per second | nbx3 |
| `pihole_query_type` | `type` | Query count by type (`A`, `AAAA`, `HTTPS`, ...) | nbx3 |
| `pihole_reply_type` | `type` | Reply count by type (`IP`, `NXDOMAIN`, `CNAME`, ...) | nbx3 |
| `pihole_query_status` | `status` | Query count by status (`FORWARDED`, `CACHE`, `GRAVITY`, ...) | new |
| `pihole_clients_ever_seen` | - | Total clients ever seen | nbx3 |
| `pihole_unique_clients` | - | Unique active clients | nbx3 |
| `pihole_domains_blocked` | - | Domains on blocklist (gravity) | nbx3 |
| `pihole_gravity_last_update_timestamp_seconds` | - | Unix time of the last gravity update. Omitted when FTL reports 0 (unknown) | new |
| `pihole_blocking_enabled` | - | Whether blocking is enabled (1=yes, 0=no) | nbx3 |
| `pihole_blocking_timer_seconds` | - | Seconds until the blocking timer reverts the blocking state. Present only while a timer runs | new |

### Top domains and clients (`/api/stats/top_domains`, `/api/stats/top_clients`, top 10 each)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_top_queries` | `domain` | Top permitted domain query count | nbx3 |
| `pihole_top_ads` | `domain` | Top blocked domain count | nbx3 |
| `pihole_top_sources` | `client`, `name` | Top client query count | nbx3 |
| `pihole_top_sources_blocked` | `client`, `name` | Top blocked client count | nbx3 |

### Upstreams (`/api/stats/upstreams`)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_upstream_queries` | `upstream`, `name`, `port` | Queries sent to upstream | nbx3 |
| `pihole_upstream_response_time_seconds` | `upstream`, `name`, `port` | Upstream avg response time | nbx3 |
| `pihole_upstream_response_time_stddev_seconds` | `upstream`, `name`, `port` | Upstream response time standard deviation | new |

The `port` label is new on all upstream series. `upstream` holds the IP address, so two resolvers on the same IP with different ports (for example `127.0.0.1#5335` and `127.0.0.1#5353`) produce separate series. The `cache` and `blocklist` entries carry `port="-1"`.

### DHCP and network (`/api/dhcp/leases`, `/api/network/devices`, `/api/info/metrics`)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_dhcp_leases_total` | - | Number of active DHCP leases | nbx3 |
| `pihole_dhcp_lease` | `ip`, `mac`, `hostname`, `expires` | DHCP lease info (value=1) | nbx3 |
| `pihole_dhcp_messages` | `type` | DHCP messages by type since FTL start (`ack`, `offer`, `request`, ...) | new |
| `pihole_network_devices_total` | - | Discovered network devices | nbx3 |

### DNS cache (`/api/info/metrics`)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_dns_cache_size` | - | DNS cache size | new |
| `pihole_dns_cache_inserted` | - | DNS cache insertions since FTL start | new |
| `pihole_dns_cache_evicted` | - | DNS cache entries evicted before expiry since FTL start | new |
| `pihole_dns_cache_expired` | - | DNS cache entries expired since FTL start | new |
| `pihole_dns_cache_immortal` | - | DNS cache entries that never expire | new |
| `pihole_dns_replies` | `type` | DNS replies by type since FTL start (`forwarded`, `unanswered`, `local`, `optimized`, `auth`) | new |

The cache insert, evict and expire counters, `pihole_dns_replies` and `pihole_dhcp_messages` count up from FTL start and reset when FTL restarts. Query them with `rate()`.

### System (`/api/info/system`, `/api/info/sensors`, `/api/info/version`)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_system_uptime_seconds` | - | System uptime in seconds | nbx3 |
| `pihole_system_memory_usage_percent` | - | Memory usage percentage | nbx3 |
| `pihole_system_cpu_usage_percent` | - | CPU usage percentage | nbx3 |
| `pihole_system_load1` | - | System load average over 1 minute | new |
| `pihole_system_load5` | - | System load average over 5 minutes | new |
| `pihole_system_load15` | - | System load average over 15 minutes | new |
| `pihole_system_temperature_celsius` | - | CPU temperature, converted to Celsius from the unit FTL reports | nbx3 |
| `pihole_system_temperature_hot_limit_celsius` | - | CPU temperature hot limit, in Celsius | new |
| `pihole_version_info` | `ftl`, `web`, `core` | Version info (value=1) | nbx3 |
| `pihole_update_available` | `component` | Whether a newer version is available (1=yes, 0=no) for `core`, `web`, `ftl`, and `docker` on Docker installs | new |

### FTL and database (`/api/info/ftl`, `/api/info/database`)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_ftl_pid` | - | FTL process ID | nbx3 |
| `pihole_ftl_uptime_seconds` | - | FTL uptime in seconds | new |
| `pihole_ftl_cpu_usage_percent` | - | FTL CPU usage percentage | new |
| `pihole_ftl_memory_usage_percent` | - | FTL memory usage percentage | new |
| `pihole_ftl_database_gravity` | - | Gravity database entries | nbx3 |
| `pihole_ftl_database_groups` | - | Groups in database | nbx3 |
| `pihole_ftl_database_lists` | - | Lists in database | nbx3 |
| `pihole_ftl_database_clients` | - | Clients in database | nbx3 |
| `pihole_ftl_database_domains_allowed` | - | Allowed domains in database | nbx3 |
| `pihole_ftl_database_domains_denied` | - | Denied domains in database | nbx3 |
| `pihole_ftl_database_regex_allowed` | - | Allowed regex filters in database | new |
| `pihole_ftl_database_regex_denied` | - | Denied regex filters in database | new |
| `pihole_database_size_bytes` | - | FTL database size | nbx3 |
| `pihole_database_queries` | - | Queries in database | nbx3 |
| `pihole_database_queries_disk` | - | Queries in on-disk database | new |

`pihole_ftl_cpu_usage_percent` and `pihole_ftl_memory_usage_percent` come from `/api/info/system`.

### Management (`/api/groups`, `/api/lists`, `/api/domains/*`, `/api/info/messages/count`)

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_groups_total` | - | Number of groups | nbx3 |
| `pihole_gravity_lists_total` | - | Number of configured adlists | nbx3 |
| `pihole_domains_allow_total` | - | Allowlisted domains | nbx3 |
| `pihole_domains_deny_total` | - | Denylisted domains | nbx3 |
| `pihole_messages_total` | - | System messages/warnings | nbx3 |

### Exporter

| Metric Name | Labels | Description | Since |
|---|---|---|---|
| `pihole_exporter_scrape_duration_seconds` | - | Time taken to scrape Pi-hole | nbx3 |
| `pihole_exporter_scrape_success` | - | 1 when every API request of the scrape succeeded, 0 on a failed login, endpoint error, decode error or timeout | nbx3 |
| `pihole_exporter_endpoint_up` | `endpoint` | Whether the last request to a Pi-hole API endpoint succeeded (1/0) | new |
| `pihole_exporter_build_info` | `version`, `goversion` | Exporter build info (value=1) | new |

When one endpoint fails, the exporter still emits the series from the endpoints that answered and sets `pihole_exporter_endpoint_up{endpoint="..."}` to 0 for the failed one. The exporter does not cache a failed scrape, so the next scrape retries.

## Quick Start

### Environment Variables

| Environment Variable | Default | Description |
|---|---|---|
| `PIHOLE_URL` | `http://localhost` | Pi-hole base URL, `http` or `https`. A trailing `/` is removed |
| `PIHOLE_PASSWORD` | empty | App password or web password. Leave empty for a Pi-hole without a password |
| `PIHOLE_PORT` | `443` for https, `80` for http | Pi-hole port. Used only when `PIHOLE_URL` has no port |
| `EXPORTER_PORT` | `9617` | Port of the metrics HTTP server |
| `SKIP_TLS_VERIFY` | `false` | Set to `true`, `1` or `yes` to accept a self-signed Pi-hole certificate |
| `CACHE_TTL` | `30` | Seconds to reuse the last successful scrape. `0` fetches on every scrape |
| `SCRAPE_TIMEOUT` | `10` | Time budget in seconds for all API requests of one scrape |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` (case-insensitive). `fatal` maps to `error`, `none` turns logging off |

An empty variable uses the default. An invalid number, port or URL stops the exporter at startup with an error that names the variable. Logs are JSON on stdout.

Create an app password in the Pi-hole web interface (Settings, Web interface / API) so the exporter does not need the admin password. Each running exporter holds one API session. If Pi-hole answers with `api_seats_exceeded`, the scrape fails; raise `webserver.api.max_sessions` or remove stale sessions in the Pi-hole UI.

### Running with Docker (recommended)

The release workflow publishes images for `linux/amd64` and `linux/arm64` to [Docker Hub](https://hub.docker.com/r/szpaczyn/pihole-exporter) and GHCR:

- `docker.io/szpaczyn/pihole-exporter`
- `ghcr.io/szpaczyna/pihole-exporter`

```bash
docker run \
  --name pihole-exporter \
  -p 9617:9617 \
  -e PIHOLE_URL=https://pihole.lan \
  -e PIHOLE_PASSWORD=your-app-password \
  -e SKIP_TLS_VERIFY=true \
  szpaczyn/pihole-exporter:latest
```

The exporter serves metrics at `http://localhost:9617/metrics`. Prometheus scrape config:

```yaml
scrape_configs:
  - job_name: pihole-exporter
    static_configs:
      - targets: ["pihole-exporter:9617"]
```

### Running from Source

Requires Go 1.27.

```bash
git clone https://github.com/szpaczyna/pihole-exporter.git
cd pihole-exporter
go build -o pihole-exporter ./cmd/exporter

export PIHOLE_URL=https://pihole.lan
export PIHOLE_PASSWORD=your-app-password
./pihole-exporter
```

## Grafana dashboard

![Pi-hole dashboard: overview, DNS queries and query breakdown rows](assets/dashboard.png)

The dashboard is in [`dashboards/pihole-exporter.json`](dashboards/pihole-exporter.json) (uid `pihole-exporter`, title `Pi-hole`). It has a panel for every exported metric family. It uses the classic dashboard JSON model with `schemaVersion` 42, needs Grafana 12 or newer, and was tested with Grafana 13.4.1.

To import it through the UI, open **Dashboards > New > Import**, upload the JSON file and pick your Prometheus datasource when Grafana asks for it. To switch to a different Prometheus datasource later, use the **Datasource** dropdown at the top of the dashboard and save.

The dev stack in `docker-compose.yml` provisions the same file from `dashboards/`. A provisioned copy has no import prompt, so the **Datasource** dropdown falls back to the default Prometheus datasource.

## Development

### Make targets

| Target | Description |
|---|---|
| `make build-exporter` | Builds the exporter (default target) |
| `make start-exporter` | Runs the exporter against the compose Pi-hole on `localhost:8080` with the placeholder password `password` |
| `make test` | Runs `go test ./... -race` |
| `make vet` | Runs `go vet ./...` |
| `make fmt` | Runs `gofmt -w .` |
| `make docker-build-exporter` | Builds the multi-arch image with `docker buildx` |
| `make docker-push-exporter` | Builds and pushes the image to `$(DOCKER_USERNAME)/$(IMAGE_NAME)` |

### Start local services (Pi-hole, Prometheus, Grafana)

```bash
docker compose up -d
make start-exporter
```

The stack binds all ports to `127.0.0.1`: Pi-hole web on `8080`, Prometheus on `9090` and Grafana on `3000` (login `admin`/`admin`). Prometheus scrapes the exporter on the host through `host.docker.internal:9617`. The Pi-hole and Grafana passwords in `docker-compose.yml` are placeholders for local use. Stop the stack with `docker compose down -v`.

### Tests

```bash
make test
```

The tests run against scrubbed Pi-hole API responses in `pkg/pihole/testdata`. `internal/exporter/testdata/metrics.golden` holds the expected `/metrics` output for those fixtures, and `internal/exporter/testdata/golden-absent.txt` lists families the fixtures do not produce. After an intentional metric change, regenerate the golden file and review the diff:

```bash
go test ./internal/exporter -run TestGolden -update
```

## Migration from nbx3/pihole-exporter

The environment variables, metric names, metric types and help strings match nbx3/pihole-exporter v1.2.0, so existing scrape configs and dashboards keep working after you swap the image. The differences:

| Area | nbx3/pihole-exporter | pihole-exporter |
|---|---|---|
| Image | `ghcr.io/nbx3/pihole-exporter` | `szpaczyn/pihole-exporter` or `ghcr.io/szpaczyna/pihole-exporter` |
| `PIHOLE_PASSWORD` | required | optional, empty means a Pi-hole without a password |
| `SCRAPE_TIMEOUT` | not available | time budget per scrape, default `10` seconds |
| Logs | text | JSON on stdout. `LOG_LEVEL` accepts the old values in any case |
| Missing API fields | reported as 0 | series omitted |
| `pihole_exporter_scrape_success` | 1 even when some requests failed | 0 when any request of the scrape fails |
| Upstream series | labels `upstream`, `name` | labels `upstream`, `name`, `port` |
| `pihole_system_temperature_celsius` | not reported on FTL v6 | read from `/api/info/sensors` and converted to Celsius |
| API session | left open on exit | deleted on SIGINT and SIGTERM |
| HTTP paths | `/metrics`, `/health`, landing page on `/` | `/metrics` and `/health` (returns `OK` without contacting Pi-hole), no landing page |

The exporter registers only its own collector, so `/metrics` contains no `go_*` or `process_*` series. Liveness and readiness probes on `/health` keep working.

Queries that aggregate upstream series by `upstream` alone may now return one series per port. Add `port` to the `by` clause or use `sum by (upstream, name)`.

## Contributing

Contributions are welcome. Open an issue or a pull request.

### How to Contribute

1. Fork the repository
2. Create a feature branch (`git checkout -b feat/my-change`)
3. Commit your changes with a [Conventional Commits](https://www.conventionalcommits.org/) message (`git commit -m 'feat: add my change'`)
4. Push to the branch (`git push origin feat/my-change`)
5. Open a Pull Request

## Credits

This exporter is an independent Go reimplementation of [nbx3/pihole-exporter](https://github.com/nbx3/pihole-exporter) by Nick Byrne (MIT). It keeps that project's metric contract, and the dashboard is adapted from its dashboard. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## License

MIT. See [LICENSE](LICENSE) file for details.
