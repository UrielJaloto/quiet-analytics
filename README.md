# quiet-analytics

Privacy-first web analytics for teams: no cookies, no personal data, one script tag.

![Go version](https://img.shields.io/github/go-mod/go-version/UrielJaloto/quiet-analytics)
![License](https://img.shields.io/badge/license-Apache--2.0-blue)

## Highlights

- 763 accepted events per second through one collector, p99 latency 339 ms, every accepted event counted exactly once after the run.
- Container image of 12 MB: one static binary on a distroless base, running as `nonroot`.
- 100.0% statement coverage across unit, integration and end-to-end suites, measured on the real binary.
- No IP address, user agent or cookie is ever stored.

## Architecture

```mermaid
flowchart LR
    browser[Browser with script.js] -->|POST /api/event| collector
    subgraph quiet[quiet binary]
        collector[collector role]
        enricher[enricher role]
        api[api role: dashboard and Stats API]
    end
    collector -->|raw hits| redpanda[(Redpanda topic)]
    redpanda --> enricher
    enricher -->|events| clickhouse[(ClickHouse)]
    collector -->|site directory, daily salts| postgres[(PostgreSQL)]
    api --> postgres
    api --> clickhouse
    user[Team member] --> api
    client[API client] -->|Bearer key| api
```

Each role can run alone (`quiet collector`, `quiet enricher`, `quiet api`) or all three in one process (`quiet`).

## Ingestion flow

```mermaid
sequenceDiagram
    participant B as Browser
    participant C as Collector
    participant R as Redpanda
    participant E as Enricher
    participant P as PostgreSQL
    participant H as ClickHouse
    B->>C: POST /api/event {d, n, u, r, w}
    C->>C: validate, drop bots and unknown sites, rate limit per IP
    C->>P: daily salt (cached)
    C->>C: visitor hash = hash(salt, site, IP, user agent); country, browser, OS
    C->>R: hit without IP or user agent
    C-->>B: 202 Accepted
    E->>R: poll batch
    E->>E: sessions (30 min inactivity), sources, UTM
    E->>H: insert batch (ReplacingMergeTree)
    E->>R: commit offsets
```

## Performance

Command, against `env/loadtest.compose.yaml` (2000 visitors, 64 concurrent senders, 60 s):

```sh
docker compose -f env/loadtest.compose.yaml --profile app up -d --build --wait
cd packages/loadtest && go run . -collector http://localhost:8081 -api http://localhost:8080
```

Hardware: Intel Core i7-13700F (24 threads), 16 GB RAM, Windows 10 with Docker Desktop.

| Metric | Value |
|---|---|
| Requests | 45889 |
| Accepted events | 45889 |
| Accepted events per second | 763 |
| p50 latency | 50.86 ms |
| p95 latency | 213.32 ms |
| p99 latency | 339.19 ms |

After sending, the tool polls the Stats API until the stored pageviews equal the accepted events and checks the visitor count; the run above passed. A second run that restarted the product container during traffic also lost no accepted event.

## Privacy

- The IP address and user agent never leave the collector request: they are used in memory and dropped.
- Visitors are counted with a hash of a daily random salt, the site, the IP and the user agent. The salt changes every day and old salts are deleted, so hashes from different days cannot be linked.
- Location is the country only, from the DB-IP Lite database. No city, region or coordinates.
- No cookies, no local storage, no fingerprinting beyond the daily hash.
- Deleting a site deletes its events.

## Testing

| Suite | What it proves | Command |
|---|---|---|
| Unit | domain rules, services, controllers and middleware in isolation | `go test -race ./...` |
| Integration | repositories, ClickHouse queries and the Kafka client against real PostgreSQL, ClickHouse and Redpanda | `go test -race -tags integration ./...` |
| End-to-end | the built binary end to end: ingestion to dashboard, privacy scan of every store, redelivery deduplication, accounts and roles, Stats API contract against `docs/openapi.json` | `go test -race -tags integration ./internal/test/e2e` |
| Architecture | layer and context dependencies, third-party imports per package | `go test ./internal/test` |
| Coverage gate | 100.0% of statements, binaries included | `go test -race -tags integration -cover -coverpkg=./... ./... -args -test.gocoverdir=cover` |

The integration and end-to-end suites need the resources: `docker compose -f env/compose.yaml up -d --wait postgres clickhouse redpanda`.

## Quickstart

```sh
docker compose -f env/compose.yaml --profile app up -d --build --wait
```

Open `http://localhost:8080`, sign up, add a site and paste the snippet from its settings into the `<head>` of your pages:

```html
<script defer data-domain="example.com" src="http://localhost:8081/script.js"></script>
```

Custom events: `window.quiet("signup")`.

## API

The Stats API is described in [`docs/openapi.json`](docs/openapi.json). Create a key on the team page, then:

```sh
curl -H "Authorization: Bearer qa_..." "http://localhost:8080/api/v1/stats/aggregate?site_id=example.com&period=7d"
```

## Observability

- Prometheus metrics on port 9090: `quiet_events_received_total`, `quiet_events_enriched_total`, `quiet_enrich_batch_seconds`, `quiet_sessions_started_total`, `quiet_active_sessions`, `quiet_http_requests_total`, `quiet_http_request_duration_seconds`.
- The compose stack provisions Prometheus on port 9091 and a Grafana dashboard on port 3000.
- Tracing: set `QUIET_OTLP_ENDPOINT` to an OTLP HTTP endpoint; `QUIET_TRACE_RATIO` sets the sampling ratio.
- Structured JSON logs on stdout.

## Self-hosting

See [`docs/self-hosting.md`](docs/self-hosting.md) for configuration, the Helm chart, country data, scaling, backups and upgrades.

## Design decisions

- Redpanda between collector and enricher: the collector never blocks on ClickHouse and survives its downtime.
- ReplacingMergeTree with `FINAL`: exact counts under at-least-once delivery.
- Daily salt in PostgreSQL: every replica hashes the same way, and old hashes become unlinkable when the salt is deleted.
- One binary with roles: one image to build and ship, scaled per role in Kubernetes.
- Server-rendered dashboard with `html/template` and SVG charts: no JavaScript bundle, strict Content Security Policy.
- Own GeoIP and user agent lookup: no external service sees visitor data.

## Tech stack

Go 1.27, PostgreSQL 18 (pgx), ClickHouse 25.8 (clickhouse-go), Redpanda 25.2 (franz-go), Prometheus client, OpenTelemetry, argon2id, Docker, Helm.

## Project layout

```
cmd/quiet/                  composition root
internal/
  domain/                   business types and rules
  services/                 use cases
  presentation/             collector, dashboard, Stats API, middleware
  infrastructure/           PostgreSQL, ClickHouse, Kafka, GeoIP, mail, metrics, tracing, config
  test/                     architecture and end-to-end tests
docs/                       OpenAPI contract, self-hosting guide
env/                        compose stacks, Prometheus, Grafana, Helm chart
packages/loadtest/          load test tool
```

## License

Apache-2.0. See [LICENSE](LICENSE).

Country data: IP Geolocation by [DB-IP](https://db-ip.com), CC BY 4.0.
