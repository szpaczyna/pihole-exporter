Go Prometheus exporter for the Pi-hole v6 REST API, with a Grafana dashboard and a Docker Compose dev stack. It keeps the metric contract of nbx3/pihole-exporter v1.2.0.

## Repository layout

- `cmd/exporter`: entrypoint, environment config, logging, HTTP server and shutdown.
- `internal/exporter`: collector (`exporter.go`) and metric definitions (`metrics.go`).
- `internal/exporter/testdata/metrics.golden`: expected `/metrics` output for the fixtures. `golden-absent.txt` lists families the fixtures do not produce.
- `pkg/pihole`: Pi-hole API client, session handling (`auth.go`) and response types (`types.go`).
- `pkg/pihole/testdata`: scrubbed API responses from a live FTL v6.8. Files ending in `_custom.json` are hand-edited for cases the live Pi-hole cannot produce.
- `dashboards/pihole-exporter.json`: Grafana dashboard. `grafana/provisioning`: datasource and dashboard provisioning for the compose stack.
- `prometheus/prometheus.yml`: scrape config used by `docker-compose.yml`.
- `docker-compose.yml`: dev stack with Pi-hole, Prometheus and Grafana. `Dockerfile`: exporter image.
- `makefile` (lowercase) holds the build, test and image targets.
- `THIRD_PARTY_NOTICES.md`: MIT notice for the parts adapted from nbx3/pihole-exporter.

## Commands to prefer

- `make test` runs `go test ./... -race`. `make vet` runs `go vet ./...`. `make build-exporter` builds the exporter.
- `make fmt` runs `gofmt -w .` and rewrites files across the repo. Review the diff afterwards.
- `go test ./internal/exporter -run TestGolden -update` regenerates `metrics.golden`. Review the diff before committing it.
- `docker compose up -d` starts the dev stack. `make start-exporter` runs the exporter against the compose Pi-hole on `localhost:8080` with the placeholder password.
- Ask before `make docker-push-exporter` and `make docker-build-push-exporter`. They push an image to a registry.

## CI and validation rules

- `.github/workflows/continuous-integration.yml` is the source of truth. It runs on pull requests, manual dispatch and `workflow_call`.
- The `lint` job runs hadolint on `Dockerfile` (failure threshold `error`) and yamllint on the whole repo.
- The `test` job runs, in order: `go mod tidy` followed by `git diff --exit-code`, a `gofmt -l` check, `go vet ./...`, `go test -race ./...`, `go build ./...`. Run the same sequence locally before opening a pull request.
- `.github/workflows/docker-build.yml` builds the image for `linux/amd64` and `linux/arm64` on pull requests without pushing.

## Release and commits

- Use Conventional Commits. Pull requests are squash-merged, so the PR title becomes the commit on `main`.
- The protect-main ruleset requires signed commits. Do not push to `main` directly.
- Release Please (`.github/workflows/release.yml`, on push to `main`) reads the commits. The first release is 0.1.0. Before 1.0.0, `feat:` raises the minor version and `fix:` the patch version.
- When a release is created, the same workflow calls the CI workflow, then pushes the image to Docker Hub (`szpaczyn/pihole-exporter`) and GHCR (`ghcr.io/szpaczyna/pihole-exporter`) with the version passed as the `VERSION` build argument.
- Renovate titles dependency updates `fix(deps): ...` and labels them `dependencies` and `patch`, so they release as patch versions.
- Do not edit `CHANGELOG.md` or `.release-please-manifest.json` by hand.
- Ask before committing, and show the commit message first. Do not add AI attribution (for example `Co-Authored-By`) to commits, PRs or messages.

## Secrets rules

- The exporter reads `PIHOLE_URL`, `PIHOLE_PASSWORD`, `PIHOLE_PORT`, `EXPORTER_PORT`, `SKIP_TLS_VERIFY`, `CACHE_TTL`, `SCRAPE_TIMEOUT` and `LOG_LEVEL` from the environment. Document new variables in `README.md`.
- Credentials for the maintainer's Pi-hole live in `~/.config/pihole-exporter/pihole.env` (mode 600, outside the repo). Load the file only inside the command that needs it, in a subshell: `( set -a; . ~/.config/pihole-exporter/pihole.env; set +a; <command> )`.
- Do not print, copy, `cat` or grep that file, and do not run `set -x` or `env` in those subshells. Pass values to containers by name (`docker run -e PIHOLE_URL -e PIHOLE_PASSWORD ...`), not with `--env-file` and not in argv.
- Never log or write the password or the session ID (`X-FTL-SID`) to any file, fixture or log line.
- The `password` values in `docker-compose.yml`, `makefile` and `README.md` are placeholders for local use. The compose Grafana login `admin`/`admin` is a local default.

## Fixtures

- The repo is public. Scrub every fixture of personal data before committing it: client IPs to `192.0.2.x` or `2001:db8::x`, MACs to `02:00:00:00:00:xx`, hostnames to `host-N.lan`, queried domains to `example-N.com` or `ads-N.example`. Public upstream resolvers stay as they are.
- Keep the JSON structure and numeric values of a fixture unchanged when scrubbing.
- Keep raw API captures outside the repo.

## Go rules

- Keep `go.mod` and `go.sum` tidy. CI fails on drift.
- Metric names, types, labels and help strings are a public contract shared with nbx3/pihole-exporter. Keep the nbx3 help strings verbatim. When you change a metric, update `metrics.golden`, `README.md` and the dashboard in the same change.
- Emit no series for a field the API omits. Do not report 0 for missing data.
- The client sends requests one at a time over one connection (`MaxConnsPerHost=1`), and the collector serializes scrapes with a mutex. FTL has crashed on concurrent requests, so keep both.
- Tests must not call a real Pi-hole. Use `httptest.NewServer` for the client and the fixtures in `pkg/pihole/testdata` for the collector.

## Dashboard rules

- Edit `dashboards/pihole-exporter.json` textually. Do not reformat or re-export the whole file.
- Panels and targets reference the datasource only as `{"type": "prometheus", "uid": "${datasource}"}`. `DS_PROMETHEUS` appears only in `__inputs` and in the `current` value of the `datasource` variable.
- Every metric a panel queries must exist in `internal/exporter/testdata/metrics.golden` or `internal/exporter/testdata/golden-absent.txt`, and every exported family needs a panel.
- Do not add hard-coded datasource UIDs, private addresses or queries for other exporters.
